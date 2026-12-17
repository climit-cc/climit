// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (w *Workspace) GlobalItems() []PanelItem {
	var items []PanelItem
	hasInputIcons := false
	for _, item := range w.Definition.Panels["global"] {
		hasInputIcons = hasInputIcons || item.Field == "input-icons"
		if item.Field == "count" && w.PhoneOrientation() == "" {
			continue
		}
		if !item.TerminalOnly || !w.Browser {
			items = append(items, item)
		}
	}
	if !hasInputIcons {
		items = append(items, PanelItem{Field: "input-icons", Label: "Input icons", Gap: true})
	}
	return items
}

func (w *Workspace) GlobalPanel() Panel {
	id := 0
	return buildPanel(w.GlobalItems(), w.Browser, w.GlobalRow, w.Focus.Kind == "side", func(item PanelItem) []PanelControl {
		label := "[" + item.Label + "]"
		switch item.Field {
		case "live", "mouse", "layover":
			value := w.Settings.Live
			switch item.Field {
			case "mouse":
				value = w.Settings.Mouse
			case "layover":
				value = w.Settings.Layover
			}
			prefix := "[-] "
			if value {
				prefix = "[+] "
			}
			label = prefix + item.Label
		case "count":
			label = Selector(item.Label, strconv.Itoa(w.Settings.Count))
		case "layout":
			label = Selector(item.Label, w.Definition.Layouts[w.layoutIndex()])
		case "input-icons":
			label = Selector(item.Label, inputIconLabels[w.inputIcons])
		}
		id++
		return []PanelControl{{ID: id - 1, Label: label}}
	})
}

func Selector(label, value string) string {
	if value != "" && value != "default" {
		return "[" + label + ": " + value + " ▾]"
	}
	return "[" + label + ": ▾]"
}

func (w *Workspace) layoutIndex() int {
	return max(0, slices.IndexFunc(w.Definition.Layouts, func(name string) bool {
		return strings.EqualFold(name, w.Settings.Layout)
	}))
}

// ActivateGlobal handles the standard controls declared in the global panel.
// The application binds reset and the work to run when live updates resume.
func (w *Workspace) ActivateGlobal(resume, reset func() Command) Command {
	item := w.GlobalPanel().Selection(w.GlobalRow).Item
	var toggle *bool
	switch item.Field {
	case "count":
		w.Menu, w.Choice = "count", w.Settings.Count-1
	case "layout":
		w.Menu, w.Choice = "layout", w.layoutIndex()
	case "input-icons":
		w.Menu, w.Choice = "input-icons", int(w.inputIcons)
	case "reset":
		return reset()
	case "live":
		toggle = &w.Settings.Live
	case "mouse":
		toggle = &w.Settings.Mouse
	case "layover":
		toggle = &w.Settings.Layover
	}
	if toggle == nil {
		return nil
	}
	*toggle = !*toggle
	w.arrange()
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
		return nil
	}
	suffix := " off"
	if *toggle {
		suffix = " on"
	}
	notice := w.Notice.Show(item.Label + suffix)
	if item.Field == "live" && *toggle {
		return Batch(resume(), notice)
	}
	return notice
}

func (w *Workspace) HelpRows() []string {
	rows := strings.Split(w.Definition.Help, "\n")
	legacyCommand := w.Definition.Shortcuts["command"] == "ctrl+s"
	for i, row := range rows {
		key, description, _ := strings.Cut(strings.TrimSpace(row), " ")
		switch {
		case legacyCommand && strings.EqualFold(key, "Ctrl-S"):
			rows[i] = "  Ctrl-S - save the focused pane"
		case strings.EqualFold(key, "Ctrl-H") && strings.HasSuffix(description, " help pane"):
			rows[i] = "  Ctrl-H - help for shortcuts"
		case strings.EqualFold(key, "Ctrl-L") && strings.HasSuffix(description, "press again before the notice fades to clear"):
			rows[i] = strings.Replace(row, "press again before the notice fades to clear", "twice to clear", 1)
		case strings.EqualFold(key, "Ctrl-O") && strings.HasSuffix(description, "option settings pane"):
			rows[i] = "  Ctrl-O - open a file or edit options"
		}
	}
	if legacyCommand {
		rows = append(rows, "", "Choose Show CLI cmd from the application menu to copy the active output command.")
	}
	if w.PhoneOrientation() == "" {
		rows = append(rows, "", "Output controls: < > move, + duplicate, X close.")
	}
	rows = slices.DeleteFunc(rows, func(row string) bool {
		key, _, _ := strings.Cut(strings.TrimSpace(row), " ")
		letter, ctrl := strings.CutPrefix(strings.ToLower(key), "ctrl-")
		if !ctrl {
			return false
		}
		if w.Settings.Live && "ctrl+"+letter == w.Definition.Shortcuts["run"] {
			return true
		}
		return w.Browser && slices.Contains(w.Definition.Site.HiddenHelpKeys, letter)
	})
	if w.Browser {
		rows = append(append(rows, ""), strings.Split(w.Definition.Site.Help, "\n")...)
	}
	return rows
}

// StandardChoices supplies the options common to all workspaces.
func (w *Workspace) StandardChoices() []string {
	switch w.Menu {
	case "output-select", "count":
		count := w.Settings.Count
		prefix := "OUTPUT-"
		if w.Menu == "count" {
			count, prefix = w.Definition.MaxOutputs, ""
		}
		choices := make([]string, count)
		for i := range choices {
			choices[i] = prefix + strconv.Itoa(i+1)
		}
		return choices
	case "layout":
		return w.Definition.Layouts
	case "input-icons":
		return inputIconLabels
	case "format":
		choices := make([]string, len(w.Definition.Formats))
		for i, format := range w.Definition.Formats {
			choices[i] = format.Label
		}
		return choices
	}
	return nil
}

func (w *Workspace) NextLayout() Command {
	if len(w.Definition.Layouts) == 0 {
		return nil
	}
	return w.ChangeLayout((w.layoutIndex() + 1) % len(w.Definition.Layouts))
}

func (w *Workspace) ChangeLayout(index int) Command {
	name := w.Definition.Layouts[index]
	old := w.Settings.Layout
	w.Maximized = false
	w.Settings.Layout = strings.ToLower(name)
	w.arrange()
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
	}
	if old != w.Settings.Layout {
		return w.Notice.Show(name)
	}
	return nil
}

// ChooseWorkspaceSetting applies a standard menu selection. resize updates
// application-owned output settings before the new panes run.
func (w *Workspace) ChooseWorkspaceSetting(resize func(old int)) (Command, bool) {
	switch w.Menu {
	case "output-select":
		w.SetFocus(Focus{Kind: "output", Slot: w.Choice})
		w.arrange()
		return nil, true
	case "layout":
		return w.ChangeLayout(w.Choice), true
	case "input-icons":
		return w.setInputIcons(inputIconMode(w.Choice)), true
	case "count":
		old := w.Settings.Count
		w.Settings.Count = w.Choice + 1
		for i := old; i < w.Settings.Count; i++ {
			w.Panes[i].SetContent("")
			w.Panes[i].Status = ""
		}
		for i := w.Settings.Count; i < len(w.Panes); i++ {
			w.Panes[i].Stop()
		}
		resize(old)
		if err := w.saveSettings(); err != nil {
			w.Status = err.Error()
			return nil, true
		}
		var cmds []Command
		for i := old; i < w.Settings.Count; i++ {
			cmds = append(cmds, w.RunPane(i))
		}
		if w.Settings.Count != old {
			cmds = append(cmds, w.Notice.Show(fmt.Sprintf("Output panes: %d", w.Settings.Count)))
		}
		return Batch(cmds...), true
	}
	return nil, false
}
