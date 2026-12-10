// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

func (w *Workspace) GlobalItems() []PanelItem {
	var items []PanelItem
	for _, item := range w.Definition.Panels["global"] {
		if item.Field == "count" && w.PhoneOrientation() == "" {
			continue
		}
		if !item.TerminalOnly || !w.Browser {
			items = append(items, item)
		}
	}
	return items
}

var globalLabel = ys.Function("climit.panels", "global-label")
var selectorLabel = ys.Function("climit.panels", "selector")
var standardChoices = ys.Function("climit.panels", "standard-choices")

func (w *Workspace) GlobalPanel() Panel {
	id := 0
	layout := ""
	if len(w.Definition.Layouts) != 0 {
		layout = w.Definition.Layouts[w.layoutIndex()]
	}
	settings := lang.NewMap("live", w.Settings.Live, "mouse", w.Settings.Mouse,
		"layover", w.Settings.Layover, "count", w.Settings.Count, "layout", layout)
	return buildPanel(w.GlobalItems(), w.Browser, w.GlobalRow, w.Focus.Kind == "side", func(item PanelItem) []PanelControl {
		label := globalLabel(item.Field, item.Label, settings).(string)
		id++
		return []PanelControl{{ID: id - 1, Label: label}}
	})
}

func Selector(label, value string) string {
	return selectorLabel(label, value).(string)
}

func (w *Workspace) layoutIndex() int {
	return max(0, slices.IndexFunc(w.Definition.Layouts, func(name string) bool {
		return strings.EqualFold(name, w.Settings.Layout)
	}))
}

// ActivateGlobal handles the standard controls declared in the global panel.
// The application binds reset and the work to run when live updates resume.
func (w *Workspace) ActivateGlobal(resume, reset func() Command) Command {
	items := w.GlobalItems()
	if w.GlobalRow < 0 || w.GlobalRow >= len(items) {
		return nil
	}
	item := items[w.GlobalRow]
	var toggle *bool
	switch item.Field {
	case "count":
		w.Menu, w.Choice = "count", w.Settings.Count-1
	case "layout":
		w.Menu, w.Choice = "layout", w.layoutIndex()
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

var helpRows = ys.Function("climit.input", "help-rows")

func (w *Workspace) HelpRows() []string {
	d := w.Definition
	return ys.StringList(helpRows(ys.Strings(strings.Split(d.Help, "\n")), w.PhoneOrientation() != "",
		w.Browser, w.Settings.Live, lang.NewSet(ys.Values(d.Site.HiddenHelpKeys)...),
		d.Shortcuts["run"], ys.Strings(strings.Split(d.Site.Help, "\n"))))
}

// StandardChoices supplies the options common to all workspaces.
func (w *Workspace) StandardChoices() []string {
	var formats []string
	for _, format := range w.Definition.Formats {
		formats = append(formats, format.Label)
	}
	result := standardChoices(w.Menu, w.Settings.Count, w.Definition.MaxOutputs,
		ys.Strings(w.Definition.Layouts), ys.Strings(formats))
	if result == nil {
		return nil
	}
	return ys.StringList(result)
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
