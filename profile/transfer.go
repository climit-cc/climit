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
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

func (a *Application) bindPlugins() {
	p := a.profile
	a.BindPlugins(tui.PluginAdapter[Output]{Source: func(o *Output) *any { return &o.Plugin }, Registry: p.Registry, Validate: p.ValidatePlugins, Resolve: a.resolve, Edit: a.editPlugin})
}

func (a *Application) resolve(slot int) (map[string]any, error) {
	p := a.profile
	source := a.state.Outputs[slot+1].Plugin
	base := filepath.Dir(a.SessionPath)
	var m map[string]any
	switch v := source.(type) {
	case string:
		if a.Host != nil {
			return nil, errors.New("plugin file references are unavailable in the browser; import settings instead")
		}
		path := a.SessionRelativePath(v)
		base = filepath.Dir(path)
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("plugin file %s: %w", path, err)
		}
		m, err = p.ReadPluginFile(b)
		if err != nil {
			return nil, err
		}
	case map[string]any:
		m = v
	}
	return a.resolveMapping(m, base)
}

func (a *Application) resolveMapping(m map[string]any, base string) (map[string]any, error) {
	if a.Host != nil && m["import"] != nil {
		return nil, errors.New("plugin imports are unavailable in the browser; inline the configuration")
	}
	if a.profile.ResolvePlugins != nil {
		return a.profile.ResolvePlugins(m, base)
	}
	return m, nil
}

func (a *Application) editPlugin() tui.Command {
	if a.Host != nil {
		return a.EditSettings()
	}
	slot := a.Active
	o := a.output()
	path, _ := o.Plugin.(string)
	text := a.profile.PluginTemplate
	if m, ok := o.Plugin.(map[string]any); ok && len(m) > 0 {
		b, err := dump(m)
		if err != nil {
			a.Status = err.Error()
			return nil
		}
		text += string(b)
	}
	return a.EditConfigFile("plugin configuration", path, text, func(data []byte) (tui.Command, error) {
		m, err := a.profile.ReadPluginFile(data)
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
		if err = a.profile.ValidatePlugins(resolved); err != nil {
			return nil, err
		}
		if path == "" {
			o := a.state.Outputs[slot+1]
			o.Plugin = m
			a.state.Outputs[slot+1] = o
			return a.RunPane(slot), nil
		}
		var cmds []tui.Command
		for i, o := range a.state.Outputs {
			if ref, ok := o.Plugin.(string); ok && a.SessionRelativePath(ref) == a.ConfigEdit.Path {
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

var snapshotSettings = ys.Function("climit.transfer", "snapshot")
var unknownOption = ys.Function("climit.transfer", "unknown-option")
var missingPlugins = ys.Function("climit.transfer", "missing-plugins?")
var missingOptions = ys.Function("climit.transfer", "missing-options?")
var copyFields = ys.Function("climit.transfer", "copy-fields")
var mergeSettings = ys.Function("climit.transfer", "merge-settings")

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
			selected := keys(t.Scope)
			var plugins map[string]any
			if slices.Contains(selected, "plugins") {
				var err error
				plugins, err = a.resolve(t.Slot)
				if err != nil {
					return nil, err
				}
				if plugins == nil {
					plugins = map[string]any{}
				}
			}
			fields := a.state.Outputs[t.Slot+1].Fields
			return ys.NativeMap(snapshotSettings(ys.Strings(selected), ys.Map(fields), plugins)), nil
		},
		Apply: func(m map[string]any, targets []int, scope tui.TransferScope, base string) (tui.Command, error) {
			selected := keys(scope)
			fields := ys.Map(m)
			selection := ys.Strings(selected)
			names := ys.Values(slices.Collect(maps.Keys(m)))
			present := lang.NewSet(names...)
			if k := unknownOption(selection, ys.Strings(keys(^tui.TransferScope(0))), present); k != nil {
				return nil, fmt.Errorf("unknown option %q", k)
			}
			if missingPlugins(selection, present).(bool) {
				return nil, errors.New("settings file is missing plugins")
			}
			var plugins map[string]any
			includePlugins := slices.Contains(selected, "plugins")
			if includePlugins {
				data, err := dump(m)
				if err != nil {
					return nil, err
				}
				plugins, err = p.ReadPluginFile(data)
				if err != nil {
					return nil, err
				}
				plugins, err = a.resolveMapping(plugins, base)
				if err != nil {
					return nil, err
				}
				if err = p.ValidatePlugins(plugins); err != nil {
					return nil, err
				}
			}
			if missingOptions(selection, present, plugins != nil).(bool) {
				return nil, errors.New("settings file is missing options")
			}
			return a.UpdateOutputs(targets, func(o Output) (Output, error) {
				next := copyFields(ys.Map(o.Fields), selection, fields)
				if o.Fields != nil || lang.Count(next) != 0 {
					o.Fields = ys.NativeMap(next)
				}
				if includePlugins {
					o.Plugin = cloneMap(plugins)
				}
				return o, p.validate(o)
			})
		},
		Decode: readFields, Merge: func(old []byte, fresh map[string]any, scope tui.TransferScope) ([]byte, error) {
			fields, err := readFields(old)
			if err != nil {
				return nil, err
			}
			pluginAPIs := lang.NewFnFunc0(func() any {
				var apis []string
				if p.Registry != nil {
					apis = append(apis, "import")
					for _, entry := range p.Registry() {
						apis = append(apis, entry.API)
					}
				}
				return ys.Strings(apis)
			})
			merged := mergeSettings(ys.Map(fields), ys.Map(fresh), ys.Strings(keys(scope)),
				ys.Strings(keys(^tui.TransferScope(0))), pluginAPIs,
				lang.NewFnFunc1(func(v any) any { return ys.NativeMap(v) }))
			return dump(ys.NativeMap(merged))
		},
	}, func() { a.Panes[a.Active].SelectedControl = a.OutputPanel(false).FieldID("copy", 0) })
}
