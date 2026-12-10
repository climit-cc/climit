// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// PanelItem is a heading or an application-provided field (possibly a sequence
// of controls). Gap inserts a blank row before the item.
type (
	ChoicePriority struct {
		When  []string
		Value string
	}
	PanelItem struct {
		Flags           map[string]string
		Prefer          []ChoicePriority
		Values          map[string]string
		Custom          bool
		Applies, Resets []string
		Formats         []string
		Aliases         []string
		Kind            string
		Args            []string
		Choices         []string
		Group           string
		Heading         string
		Field           string
		Label           string
		Gap             bool
		TerminalOnly    bool `yaml:"terminal-only"`
	}
)

func (p PanelItem) Configured() bool { return len(p.Args) > 0 || len(p.Flags) > 0 }

type PanelControl struct {
	ID    int
	Label string
	Plain bool
}
type Panel struct {
	Rows      []string
	Controls  []int
	positions map[int]int
	fields    map[int]PanelSelection
}

// PanelSelection identifies an application field and its entry within a group.
type PanelSelection struct {
	Item  PanelItem
	Entry int
}

func (p Panel) Selection(id int) PanelSelection { return p.fields[id] }

func (p Panel) FieldID(name string, entry int) int {
	for _, id := range p.Controls {
		f := p.fields[id]
		if f.Item.Field == name && f.Entry == entry {
			return id
		}
	}
	return -1
}

func (p Panel) Position(id int) int { return p.positions[id] }
func (p Panel) ControlAt(row int) (int, bool) {
	for _, id := range p.Controls {
		if p.positions[id] == row {
			return id, true
		}
	}
	return 0, false
}

func (d Definition) Panel(name string, browser bool, selected int, highlight bool, bind func(PanelItem) []PanelControl) Panel {
	return buildPanel(d.Panels[name], browser, selected, highlight, bind)
}

func buildPanel(items []PanelItem, browser bool, selected int, highlight bool, bind func(PanelItem) []PanelControl) Panel {
	panel := Panel{positions: map[int]int{}, fields: map[int]PanelSelection{}}
	for _, item := range items {
		if item.TerminalOnly && browser {
			continue
		}
		if item.Gap && len(panel.Rows) > 0 {
			panel.Rows = append(panel.Rows, "")
		}
		if item.Heading != "" {
			panel.Rows = append(panel.Rows, "  "+item.Heading+":")
			continue
		}
		for i, c := range bind(item) {
			panel.fields[c.ID] = PanelSelection{Item: item, Entry: i}
			panel.positions[c.ID] = len(panel.Rows)
			panel.Controls = append(panel.Controls, c.ID)
			prefix := "  "
			if c.ID == selected {
				prefix = "› "
			}
			label := c.Label
			if !c.Plain {
				label = Button(label, highlight && c.ID == selected)
			}
			panel.Rows = append(panel.Rows, prefix+label)
		}
	}
	return panel
}

// Arguments expands a configured choice into individual CLI arguments.
func (p PanelItem) Arguments(value any) ([]string, error) {
	if value == nil || value == "" {
		return nil, nil
	}
	text, ok := value.(string)
	if !ok || (p.Kind != "text" && (len(p.Choices) < 2 || !slices.Contains(p.Choices[1:], text))) {
		return nil, fmt.Errorf("invalid %s choice %v", p.Field, value)
	}
	args := make([]string, len(p.Args))
	for i, arg := range p.Args {
		args[i] = strings.ReplaceAll(arg, "{value}", text)
	}
	return args, nil
}

// InheritedChoices puts the effective default first while preserving explicit
// selection of that same value.
func InheritedChoices(choices []string, inherited string) []string {
	result := []string{DefaultChoice(inherited)}
	if inherited != "default" && slices.Contains(choices, inherited) {
		result = append(result, inherited)
	}
	for _, choice := range choices {
		if choice != "default" && choice != inherited {
			result = append(result, choice)
		}
	}
	return result
}

func DefaultChoice(value string) string {
	if value == "" {
		return "default"
	}
	return "default (" + value + ")"
}

// BindPanels connects application field values and actions to workspace
// navigation, menu placement and pointer hit testing.
func (w *Workspace) BindPanels(output func(bool) Panel, selection func() *int,
	activate func() Command, choices func() []string,
) {
	panel := func(labels bool) (Panel, *int) {
		if w.Sidebar == "global" {
			return w.GlobalPanel(), &w.GlobalRow
		}
		return output(labels), selection()
	}
	w.Bindings.SideSelection = func() int {
		p, id := panel(false)
		return p.Position(*id)
	}
	w.Bindings.MoveSide = func(delta int) {
		if w.Sidebar == "help" {
			return
		}
		p, id := panel(false)
		if at := slices.Index(p.Controls, *id); at >= 0 {
			*id = p.Controls[(at+delta+len(p.Controls))%len(p.Controls)]
		}
	}
	w.Bindings.ActivateSide = func(row int) Command {
		if row < 0 {
			return activate()
		}
		if w.Sidebar != "help" {
			p, selected := panel(false)
			if id, ok := p.ControlAt(row); ok {
				*selected = id
				return activate()
			}
		}
		return nil
	}
	w.Bindings.SideRows = func() []string {
		if w.Sidebar == "help" {
			return w.HelpRows()
		}
		p, _ := panel(true)
		rows := append(p.Rows, "")
		hints := w.Definition.PanelHints
		if w.Sidebar == "output" && hints.Output != "" {
			rows = append(rows, hints.Output)
		}
		edit := hints.Terminal
		if w.Browser {
			edit = hints.Browser
		}
		for _, hint := range []string{edit, hints.Close} {
			if hint != "" {
				rows = append(rows, hint)
			}
		}
		return rows
	}
	w.Bindings.MenuView = func() MenuView {
		items := choices()
		return MenuView{Rect: w.MenuRect(w.Bindings.SideSelection(), len(items)), Choices: items, Selected: w.Choice}
	}
}

// PanelValue binds a configured field to its control ID and current value.
// Name overrides the field label for lists of controls.
type PanelValue struct {
	ID    int
	Name  string
	Value any
}

// SettingsPanel assigns navigation positions in the definition's display order.
func (d Definition) SettingsPanel(browser bool, selected int, values map[string][]PanelValue) Panel {
	return d.outputPanel(browser, selected, values, true)
}

func (d Definition) ArgumentField(name string) (PanelItem, bool) {
	for _, item := range d.Panels["output"] {
		if item.Field == name && len(item.Args) > 0 {
			return item, true
		}
	}
	return PanelItem{}, false
}

func (d Definition) OutputPanel(browser bool, selected int, values map[string][]PanelValue) Panel {
	return d.outputPanel(browser, selected, values, false)
}

func (d Definition) outputPanel(browser bool, selected int, values map[string][]PanelValue, number bool) Panel {
	next := 0
	return d.Panel("output", browser, selected, false, func(item PanelItem) []PanelControl {
		var controls []PanelControl
		for _, v := range values[item.Field] {
			if number {
				v.ID = next
				next++
			}
			label := item.Label
			if v.Name != "" {
				label = v.Name
			}
			text, _ := v.Value.(string)
			switch item.Kind {
			case "toggles":
				mark := "[ ]"
				if value, ok := v.Value.(bool); ok {
					mark = "[-]"
					if value {
						mark = "[+]"
					}
				}
				label = mark + " " + label
			case "text":
				label += ": "
				if text != "" {
					summary := strings.Join(strings.Fields(PlainText(text)), " ")
					label += Clip(summary, 25, "…") + " "
				}
				label += "[Edit]"
			case "button":
				label = "[" + label + "]"
			case "controls":
			default:
				label = Selector(label, text)
			}
			controls = append(controls, PanelControl{ID: v.ID, Label: label, Plain: item.Kind == "toggles"})
		}
		return controls
	})
}

// NextToggle cycles an inherited boolean through its explicit values.
func NextToggle(value any) any {
	if enabled, ok := value.(bool); ok {
		if enabled {
			return false
		}
		return nil
	}
	return true
}

// ToggleArguments maps an explicit setting to its ordered CLI arguments.
func (d Definition) ToggleArguments(name string, enabled bool) []string {
	template := d.ToggleArgs.On
	if !enabled {
		template = d.ToggleArgs.Off
	}
	if template == nil && enabled {
		return []string{name}
	}
	args := make([]string, len(template))
	for i, arg := range template {
		args[i] = strings.ReplaceAll(arg, "{name}", name)
	}
	return args
}

// FieldValues stores explicit values for a pane. A missing key inherits the default.
type FieldValues map[string]any

func (v FieldValues) With(key string, value any) FieldValues {
	next := maps.Clone(v)
	if value == nil || value == "" {
		delete(next, key)
		return next
	}
	if next == nil {
		next = FieldValues{}
	}
	next[key] = value
	return next
}

// FieldArguments emits declared fields in definition order.
func (d Definition) FieldArguments(values FieldValues) ([]string, error) {
	var args []string
	for _, item := range d.Panels["output"] {
		if len(item.Args) == 0 {
			continue
		}
		extra, err := item.Arguments(values[item.Field])
		if err != nil {
			return nil, err
		}
		args = append(args, extra...)
	}
	return args, nil
}
