package profile

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	tui "github.com/climit-cc/climit"
)

func (a *Application) bindSettings() {
	p := a.profile
	a.BindSettings(tui.SettingsAdapter[Output]{Source: func(o *Output) *any { return &o.Settings }, Registry: p.Registry, Validate: p.ValidateSettings, Resolve: a.resolve, Edit: a.editSettingsFile})
}

func (a *Application) resolve(slot int) (map[string]any, error) {
	p := a.profile
	source := a.state.Outputs[slot+1].Settings
	base := filepath.Dir(a.SessionPath)
	var m map[string]any
	switch v := source.(type) {
	case string:
		if a.Host != nil {
			return nil, errors.New("settings file references are unavailable in the browser; import settings instead")
		}
		path := a.SessionRelativePath(v)
		base = filepath.Dir(path)
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("settings file %s: %w", path, err)
		}
		m, err = p.ReadSettingsFile(b)
		if err != nil {
			return nil, err
		}
	case map[string]any:
		m = v
	}
	return a.resolveMapping(m, base)
}

func (a *Application) resolveMapping(m map[string]any, base string) (map[string]any, error) {
	if a.Host != nil && m[a.profile.SettingsImportKey] != nil {
		return nil, errors.New("settings imports are unavailable in the browser; inline the configuration")
	}
	if a.profile.ResolveSettings != nil {
		return a.profile.ResolveSettings(m, base)
	}
	return m, nil
}

func (a *Application) editSettingsFile() tui.Command {
	if a.Host != nil {
		return a.EditSettings()
	}
	slot := a.Active
	o := a.output()
	path, _ := o.Settings.(string)
	text := a.profile.SettingsTemplate
	if m, ok := o.Settings.(map[string]any); ok && len(m) > 0 {
		b, err := dump(m)
		if err != nil {
			a.Status = err.Error()
			return nil
		}
		text += string(b)
	}
	return a.EditConfigFile("section settings", path, text, func(data []byte) (tui.Command, error) {
		m, err := a.profile.ReadSettingsFile(data)
		if err != nil {
			return nil, err
		}
		base := filepath.Dir(a.SessionPath)
		if path != "" {
			base = filepath.Dir(a.SessionRelativePath(path))
		}
		resolved, err := a.resolveMapping(m, base)
		if err != nil {
			return nil, err
		}
		if err = a.profile.ValidateSettings(resolved); err != nil {
			return nil, err
		}
		if path == "" {
			o := a.state.Outputs[slot+1]
			o.Settings = m
			a.state.Outputs[slot+1] = o
			return a.RunPane(slot), nil
		}
		var cmds []tui.Command
		for i, o := range a.state.Outputs {
			if ref, ok := o.Settings.(string); ok && a.SessionRelativePath(ref) == a.ConfigEdit.Path {
				cmds = append(cmds, a.RunPane(i-1))
			}
		}
		return tui.Batch(cmds...), nil
	})
}

func readFields(b []byte) (map[string]any, error) {
	m := map[string]any{}
	err := load(b, &m)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, err
}

func (a *Application) copySettings() tui.Command {
	p := a.profile
	keys := func(scope tui.TransferScope) []string {
		var keys []string
		for _, c := range p.TransferCategories() {
			if c.Scope&scope != 0 {
				keys = append(keys, p.SettingsKeys(c.Name)...)
			}
		}
		return keys
	}
	return a.OpenTransfer(p.TransferCategories(), tui.TransferCodec{
		Snapshot: func(t tui.TransferRequest) (map[string]any, error) {
			if t.Slot < 0 || t.Slot >= a.state.Count {
				return nil, errors.New("source output was removed")
			}
			m := map[string]any{}
			o := a.state.Outputs[t.Slot+1]
			for _, k := range keys(t.Scope) {
				if k == p.SettingsSection {
					v, err := a.resolve(t.Slot)
					if err != nil {
						return nil, err
					}
					if v == nil {
						v = map[string]any{}
					}
					m[k] = v
				} else {
					m[k] = o.Fields[k]
				}
			}
			return m, nil
		},
		Apply: func(m map[string]any, targets []int, scope tui.TransferScope, base string) (tui.Command, error) {
			selected := keys(scope)
			if !slices.Equal(selected, []string{p.SettingsSection}) {
				all := keys(^tui.TransferScope(0))
				for k := range m {
					if !slices.Contains(all, k) {
						return nil, fmt.Errorf("unknown option %q", k)
					}
				}
			}
			var section map[string]any
			for _, k := range selected {
				if k != p.SettingsSection {
					continue
				}
				if _, ok := m[k]; !ok && len(selected) > 1 {
					return nil, fmt.Errorf("settings file is missing %s", p.SettingsSection)
				}
				data, err := dump(m)
				if err != nil {
					return nil, err
				}
				section, err = p.ReadSettingsFile(data)
				if err != nil {
					return nil, err
				}
				section, err = a.resolveMapping(section, base)
				if err != nil {
					return nil, err
				}
				if err = p.ValidateSettings(section); err != nil {
					return nil, err
				}
			}
			if section != nil && len(selected) > 1 {
				present := false
				for _, k := range selected {
					if k != p.SettingsSection {
						if _, ok := m[k]; ok {
							present = true
							break
						}
					}
				}
				if !present {
					return nil, errors.New("settings file is missing options")
				}
			}
			return a.UpdateOutputs(targets, func(o Output) (Output, error) {
				for _, k := range selected {
					if k == p.SettingsSection {
						o.Settings = cloneMap(section)
					} else {
						o.Fields = o.Fields.With(k, m[k])
					}
				}
				return o, p.validate(o)
			})
		},
		Decode: readFields, Merge: func(old []byte, fresh map[string]any, scope tui.TransferScope) ([]byte, error) {
			fields, err := readFields(old)
			if err != nil {
				return nil, err
			}
			shared := false
			for _, k := range keys(^tui.TransferScope(0)) {
				if _, ok := fields[k]; ok {
					shared = true
					break
				}
			}
			if !shared && p.SettingsSection != "" {
				m := map[string]any{}
				names := []string{}
				if p.SettingsImportKey != "" {
					names = append(names, p.SettingsImportKey)
				}
				for _, r := range p.Registry() {
					names = append(names, r.API)
				}
				for _, k := range names {
					if v, ok := fields[k]; ok {
						m[k] = v
						delete(fields, k)
					}
				}
				if len(m) > 0 {
					fields[p.SettingsSection] = m
				}
			}
			p.ClearSettings(fields, scope)
			maps.Copy(fields, fresh)
			return dump(fields)
		},
	}, func() { a.Panes[a.Active].SelectedControl = a.OutputPanel(false).FieldID("copy", 0) })
}
