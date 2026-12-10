// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "strings"

// PluginAdapter supplies registered implementations and the host configuration codec.
type PluginAdapter[O any] struct {
	Source   func(*O) *any
	Registry func() []PluginInfo
	Validate func(map[string]any) error
	Resolve  func(int) (map[string]any, error)
	Edit     func() Command
}

func (s *SessionApplication[S, O]) BindPlugins(adapter PluginAdapter[O]) { s.plugins = &adapter }

func (w *SessionApplication[S, O]) PluginControls() (controls []PluginControl) {
	o := w.document().Outputs[w.Active+1]
	source := *w.plugins.Source(&o)
	mapping, _ := source.(map[string]any)
	if path, ok := source.(string); ok {
		controls = append(controls, PluginControl{Label: "File: " + path + " [Edit file]", Field: "edit"}, PluginControl{Label: "[Copy into session]", Field: "copy"})
		var err error
		mapping, err = w.plugins.Resolve(w.Active)
		if err != nil {
			return append(controls, PluginControl{Label: err.Error(), Field: "readonly"})
		}
	}
	return append(controls, w.Definition.PluginPanel(mapping, w.plugins.Registry())...)
}

func (w *SessionApplication[S, O]) pluginChanged() Command {
	w.SyncSession()
	if err := w.SaveSession(); err != nil {
		w.Status = err.Error()
		return nil
	}
	return w.RunPane(w.Active)
}

func (w *SessionApplication[S, O]) ActivatePlugin(c PluginControl) Command {
	o := w.document().Outputs[w.Active+1]
	source := *w.plugins.Source(&o)
	if _, file := source.(string); file && c.API != "" {
		w.Status = "File settings are read-only; choose Copy into session or Edit file"
		return nil
	}
	if c.Field == "readonly" {
		return nil
	}
	w.SelectedPlugin = c
	switch c.Field {
	case "state":
		mapping, _ := source.(map[string]any)
		value, exists := mapping[c.API]
		if exists && !w.Definition.PluginDisabled(c.API, value) {
			return w.SetPluginValue("Disabled")
		}
		return w.SetPluginValue("Enabled")
	case "edit":
		return w.plugins.Edit()
	case "copy":
		mapping, err := w.plugins.Resolve(w.Active)
		if err != nil {
			w.Status = err.Error()
			return nil
		}
		o := w.document().Outputs[w.Active+1]
		*w.plugins.Source(&o) = mapping
		w.document().Outputs[w.Active+1] = o
		return w.pluginChanged()
	}
	if w.Definition.PluginField(c.API, c.Field).Kind == "document" {
		return w.EditSettings()
	}
	if len(c.Choices) > 0 {
		w.Menu = "plugin"
		w.Choice = c.Selected
		return nil
	}
	return w.EditField(c.Label, "Enter value (default or unlimited for limits). Enter: apply; Esc: cancel", "", w.SetPluginValue)
}

func (w *SessionApplication[S, O]) SetPluginValue(value string) Command {
	c := w.SelectedPlugin
	o := w.document().Outputs[w.Active+1]
	if c.Field == "source" {
		if strings.TrimSpace(value) == "" {
			w.Status = "Plugin filename is required"
			return nil
		}
		*w.plugins.Source(&o) = value
		w.document().Outputs[w.Active+1] = o
		return w.pluginChanged()
	}
	mapping, _ := (*w.plugins.Source(&o)).(map[string]any)
	next, err := w.Definition.SetPluginValue(mapping, c, value)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	// Validate only the edited API, so unavailable plugins elsewhere remain editable.
	if v, ok := next[c.API]; ok {
		if err := w.plugins.Validate(map[string]any{c.API: v}); err != nil {
			w.Status = err.Error()
			return nil
		}
	}
	*w.plugins.Source(&o) = next
	w.document().Outputs[w.Active+1] = o
	return w.pluginChanged()
}
