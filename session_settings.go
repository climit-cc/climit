// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "strings"

// SettingsAdapter supplies registered implementations and the host configuration codec.
type SettingsAdapter[O any] struct {
	Source   func(*O) *any
	Registry func() []SettingsChoice
	Validate func(map[string]any) error
	Resolve  func(int) (map[string]any, error)
	Edit     func() Command
}

func (s *SessionApplication[S, O]) BindSettings(adapter SettingsAdapter[O]) {
	s.settingsSection = &adapter
}

func (w *SessionApplication[S, O]) SettingsControls() (controls []SettingsControl) {
	o := w.document().Outputs[w.Active+1]
	source := *w.settingsSection.Source(&o)
	mapping, _ := source.(map[string]any)
	if path, ok := source.(string); ok {
		controls = append(controls, SettingsControl{Label: "File: " + path + " [Edit file]", Field: "edit"}, SettingsControl{Label: "[Copy into session]", Field: "copy"})
		var err error
		mapping, err = w.settingsSection.Resolve(w.Active)
		if err != nil {
			return append(controls, SettingsControl{Label: err.Error(), Field: "readonly"})
		}
	}
	return append(controls, w.Definition.SectionControls(mapping, w.settingsSection.Registry())...)
}

func (w *SessionApplication[S, O]) settingsChanged() Command {
	w.SyncSession()
	if err := w.SaveSession(); err != nil {
		w.Status = err.Error()
		return nil
	}
	return w.RunPane(w.Active)
}

func (w *SessionApplication[S, O]) ActivateSetting(c SettingsControl) Command {
	o := w.document().Outputs[w.Active+1]
	source := *w.settingsSection.Source(&o)
	if _, file := source.(string); file && c.API != "" {
		w.Status = "File settings are read-only; choose Copy into session or Edit file"
		return nil
	}
	if c.Field == "readonly" {
		return nil
	}
	w.SelectedSetting = c
	switch c.Field {
	case "state":
		mapping, _ := source.(map[string]any)
		value, exists := mapping[c.API]
		if exists && !w.Definition.SettingDisabled(c.API, value) {
			return w.SetSettingValue("Disabled")
		}
		return w.SetSettingValue("Enabled")
	case "edit":
		return w.settingsSection.Edit()
	case "copy":
		mapping, err := w.settingsSection.Resolve(w.Active)
		if err != nil {
			w.Status = err.Error()
			return nil
		}
		o := w.document().Outputs[w.Active+1]
		*w.settingsSection.Source(&o) = mapping
		w.document().Outputs[w.Active+1] = o
		return w.settingsChanged()
	}
	if w.Definition.SettingField(c.API, c.Field).Kind == "document" {
		return w.EditSettings()
	}
	if len(c.Choices) > 0 {
		w.Menu = "section-settings"
		w.Choice = c.Selected
		return nil
	}
	return w.EditField(c.Label, "Enter value (default or unlimited for limits). Enter: apply; Esc: cancel", "", w.SetSettingValue)
}

func (w *SessionApplication[S, O]) SetSettingValue(value string) Command {
	c := w.SelectedSetting
	o := w.document().Outputs[w.Active+1]
	if c.Field == "source" {
		if strings.TrimSpace(value) == "" {
			w.Status = "Settings filename is required"
			return nil
		}
		*w.settingsSection.Source(&o) = value
		w.document().Outputs[w.Active+1] = o
		return w.settingsChanged()
	}
	mapping, _ := (*w.settingsSection.Source(&o)).(map[string]any)
	next, err := w.Definition.SetSettingValue(mapping, c, value)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	// Validate only the edited API, so unavailable settings elsewhere remain editable.
	if v, ok := next[c.API]; ok {
		if err := w.settingsSection.Validate(map[string]any{c.API: v}); err != nil {
			w.Status = err.Error()
			return nil
		}
	}
	*w.settingsSection.Source(&o) = next
	w.document().Outputs[w.Active+1] = o
	return w.settingsChanged()
}
