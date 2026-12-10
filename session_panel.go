// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "slices"

// PanelExtensions bind application-specific controls alongside declared fields.
type PanelExtensions struct {
	ConfiguredFields bool
	Values           func(labels bool) map[string][]PanelValue
	Activate         func(PanelSelection) Command
	Inherited        func(PanelItem) string
	Copy             func() Command
	Reset            func() Command
}

func (s *SessionApplication[S, O]) OutputPanel(labels bool) Panel {
	values := map[string][]PanelValue{}
	if s.panel.Values != nil {
		values = s.panel.Values(labels)
	}
	o := s.document().Outputs[s.Active+1]
	fields := *s.adapter.Fields(&o)
	for _, item := range s.Definition.Panels["output"] {
		switch {
		case item.Field == s.Definition.SettingsSection && s.settingsSection != nil:
			for _, c := range s.SettingsControls() {
				values[item.Field] = append(values[item.Field], PanelValue{Name: c.Label})
			}
		case item.Kind == "toggles":
			for _, key := range s.Definition.Options {
				values[item.Field] = append(values[item.Field], PanelValue{Name: key, Value: fields[key]})
			}
		case len(item.Args) > 0 && !s.panel.ConfiguredFields:
			values[item.Field] = []PanelValue{{Value: fields[item.Field]}}
		case item.Field == "format":
			values[item.Field] = []PanelValue{{Value: s.Definition.Formats[s.Bindings.Format(s.Active)].Label}}
		case item.Kind == "button":
			values[item.Field] = []PanelValue{{}}
		}
	}
	return s.Definition.SettingsPanel(s.Browser, s.Panes[s.Active].SelectedControl, values)
}

func (s *SessionApplication[S, O]) SelectedField() PanelItem {
	return s.OutputPanel(false).Selection(s.Panes[s.Active].SelectedControl).Item
}

func (s *SessionApplication[S, O]) MenuChoices() []string {
	if choices := s.StandardChoices(); choices != nil {
		return choices
	}
	if s.Menu == "section-settings" && s.settingsSection != nil {
		return s.SelectedSetting.Choices
	}
	if s.Menu == "field" {
		f := s.SelectedField()
		choices := slices.Clone(f.Choices)
		if s.panel.Inherited != nil {
			choices[0] = DefaultChoice(s.panel.Inherited(f))
		}
		return choices
	}
	return s.menuLabels
}

func (s *SessionApplication[S, O]) SelectMenu() Command {
	defer s.dismissMenu()
	if cmd, handled := s.ChooseWorkspaceSetting(s.ResizeOutputs); handled {
		return cmd
	}
	o := s.document().Outputs[s.Active+1]
	switch s.Menu {
	case "section-settings":
		return s.SetSettingValue(s.SelectedSetting.Choices[s.Choice])
	case "format":
		*s.adapter.Format(&o) = s.Definition.Formats[s.Choice].ID
	case "field":
		f := s.SelectedField()
		var v any
		if s.Choice > 0 {
			v = f.Choices[s.Choice]
		}
		fields := s.adapter.Fields(&o)
		*fields = fields.With(f.Field, v)
	default:
		if s.applyChoice != nil {
			return s.applyChoice(s.Choice)
		}
		return nil
	}
	return s.SaveOutput(o)
}

func (s *SessionApplication[S, O]) ActivateSide() Command {
	if s.Sidebar == "global" {
		return s.ActivateGlobal(s.RunAll, s.panel.Reset)
	}
	if s.Sidebar != "output" {
		return nil
	}
	sel := s.OutputPanel(false).Selection(s.Panes[s.Active].SelectedControl)
	f := sel.Item
	o := s.document().Outputs[s.Active+1]
	fields := s.adapter.Fields(&o)
	switch {
	case f.Field == s.Definition.SettingsSection && s.settingsSection != nil:
		controls := s.SettingsControls()
		if sel.Entry < len(controls) {
			return s.ActivateSetting(controls[sel.Entry])
		}
		return nil
	case f.Kind == "toggles":
		key := s.Definition.Options[sel.Entry]
		next := NextToggle((*fields)[key])
		if next == false && s.Definition.ToggleArgs.Off == nil {
			next = nil
		}
		*fields = fields.With(key, next)
		return s.SaveOutput(o)
	case f.Configured() && s.panel.ConfiguredFields:
		return s.panel.Activate(sel)
	case len(f.Args) > 0:
		value, _ := (*fields)[f.Field].(string)
		if f.Kind == "text" {
			return s.EditField(f.Label, "Enter: apply  Esc: cancel", value, func(v string) Command {
				*fields = fields.With(f.Field, v)
				return s.SaveOutput(o)
			})
		}
		s.Menu, s.Choice = "field", max(0, slices.Index(f.Choices, value))
	case f.Field == "format":
		return s.action("format")
	case f.Field == "reset":
		return s.ResetOutput()
	case f.Field == "copy" && s.panel.Copy != nil:
		return s.panel.Copy()
	default:
		if s.panel.Activate != nil {
			return s.panel.Activate(sel)
		}
	}
	return nil
}

func (s *SessionApplication[S, O]) BindSessionPanel(panel PanelExtensions) {
	s.panel = panel
	s.Bindings.DismissMenu = func() { s.menuLabels, s.applyChoice = nil, nil }
	s.Bindings.Choose = s.SelectMenu
	s.BindPanels(s.OutputPanel, func() *int { return &s.Panes[s.Active].SelectedControl }, s.ActivateSide, s.MenuChoices)
}

// OpenChoices binds an application's labels and selection handler for one menu.
func (s *SessionApplication[S, O]) OpenChoices(name string, labels []string, current int, apply func(int) Command) Command {
	s.Menu, s.Choice = name, current
	s.menuLabels, s.applyChoice = labels, apply
	return nil
}
