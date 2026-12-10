// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"

	"github.com/climit-cc/climit/event"
)

// Bindings supplies the application's named commands and settings controls.
// Header buttons and shortcuts use the same action IDs.
type Bindings struct {
	PaneAction                   func(string) Command
	ShareSession                 func([]byte, string) (string, error)
	UnshareSession               func(string) ([]byte, error)
	ReloadSession                func([]byte) Command
	EncodeSession                func() ([]byte, error)
	OutputText                   func(int) string
	ValidateSession, LoadSession func([]byte) error
	PaneArgs                     func(int) ([]string, error)
	PaneRequest                  func(int) (PaneRequest, error)
	Result                       func(Result)

	Preview       func(string) Command
	Actions       map[string]func() Command
	Changed       func() Command
	Save          func() error
	Format        func(slot int) int
	MenuView      func() MenuView
	Choose        func() Command
	DismissMenu   func()
	SideSelection func() int
	SideRows      func() []string
	MoveSide      func(delta int)
	ActivateSide  func(row int) Command // -1 activates the current selection.
}

func (w *Workspace) arrange() { w.Geometry(w.Bindings.SideRows) }
func (w *Workspace) dismissMenu() {
	w.Menu = ""
	if w.Bindings.DismissMenu != nil {
		w.Bindings.DismissMenu()
	}
}

func (w *Workspace) dismissSide() {
	w.Sidebar = ""
	w.SetFocus(Focus{"output", w.Active})
	w.arrange()
}

func (w *Workspace) action(name string) Command {
	if fn := w.Bindings.Actions[name]; fn != nil {
		return fn()
	}
	switch name {
	case "<", ">", "+", "X":
		if w.Bindings.PaneAction != nil {
			return w.Bindings.PaneAction(name)
		}
	case "edit-settings":
		if w.Bindings.EncodeSession != nil {
			return w.EditSettings()
		}
	case "title":
		if !w.Browser && w.RepositoryURL != "" {
			return w.OpenURL(w.RepositoryURL, OpenBrowser)
		}
	case "web":
		if w.Bindings.ShareSession != nil {
			return w.OpenWeb()
		}
	case "share":
		if w.Bindings.ShareSession != nil {
			return w.Share()
		}
	case "paneedit":
		if w.Bindings.EncodeSession != nil {
			return w.EditFocused()
		}
	case "run":
		if w.Bindings.PaneArgs != nil {
			return w.RunAll()
		}
	case "command":
		if w.Bindings.PaneArgs != nil {
			return w.ShowCLICommand()
		}
	case "layout":
		return w.NextLayout()
	case "config":
		w.OpenSide("global")
	case "pane-config":
		w.OpenSide("output")
	case "help":
		w.OpenSide("help")
	case "pane":
		w.PanePending = true
	case "tab":
		if w.Focus.Kind == "input" {
			w.Input.InsertString("\t")
			return Batch(w.changed(), w.Notice.Show("Tab inserted"))
		}
	case "insert":
		if w.Focus.Kind == "output" {
			w.Input.SetValue(w.Panes[w.Focus.Slot].Raw)
			w.SetFocus(Focus{Kind: "input"})
			return Batch(w.changed(), w.Notice.Show("Output copied to input"))
		}
	case "clear":
		w.Input.SetValue("")
		w.SetFocus(Focus{Kind: "input"})
		return Batch(w.changed(), w.Notice.Show("Input cleared"))
	case "maximize":
		w.Maximized = !w.Maximized
		w.arrange()
		if w.Maximized {
			return w.Notice.Show("Pane maximized")
		}
		return w.Notice.Show("Layout restored")
	case "quit":
		if err := w.saveSettings(); err != nil {
			w.Status = err.Error()
			return nil
		}
		for i := range w.Panes {
			w.Panes[i].Stop()
		}
		return Quit
	case "format":
		w.Menu = "format"
		w.Choice = w.Bindings.Format(w.Active)
	case "output":
		if w.PhoneOrientation() != "" {
			w.Menu = "output-select"
			w.Choice = w.Active
		}
	}
	w.arrange()
	return nil
}

// HandleKey dispatches keyboard input after application-specific dialogs.
func (w *Workspace) HandleKey(k event.Key) Command {
	key := k.String()
	if key == "ctrl+c" && !w.QuitPending {
		w.QuitPending = true
		return nil
	}
	w.QuitPending = false
	if key == "ctrl+c" || key == w.Definition.Shortcuts["quit"] {
		return w.action("quit")
	}
	if w.Menu != "" {
		switch key {
		case "esc":
			w.dismissMenu()
		case "up", "left", "down", "right":
			count := len(w.Bindings.MenuView().Choices)
			if count > 0 {
				delta := 1
				if key == "up" || key == "left" {
					delta = -1
				}
				w.Choice = (w.Choice + count + delta) % count
			}
		case "enter", "space":
			return w.Bindings.Choose()
		}
		return nil
	}
	switch key {
	case "tab", "shift+tab":
		w.Navigate(key == "shift+tab")
		return nil
	case "pgup":
		w.Page(-1)
		return nil
	case "pgdown":
		w.Page(1)
		return nil
	case "esc":
		if w.Maximized {
			w.Maximized = false
			w.arrange()
		} else if w.Sidebar != "" {
			w.dismissSide()
		}
		return nil
	}
	for name, shortcut := range w.Definition.Shortcuts {
		if key != shortcut {
			continue
		}
		if name == "config" {
			switch w.Focus.Kind {
			case "output", "format", "pane-config":
				if w.Definition.hasOutputOptions() {
					return w.action("pane-config")
				}
			case "side":
				if w.Sidebar == "output" {
					w.dismissSide()
					return nil
				}
			}
		}
		return w.action(name)
	}
	if w.Focus.Kind == "side" {
		switch key {
		case "up", "down":
			delta := 1
			if key == "up" {
				delta = -1
			}
			w.ManualScroll = false
			if w.Sidebar == "help" {
				w.Scroll += delta
			} else {
				w.Bindings.MoveSide(delta)
			}
		case "enter", "space":
			return w.Bindings.ActivateSide(-1)
		}
		return nil
	}
	if (key == "enter" || key == "space") && w.Focus.Kind != "input" {
		return w.action(w.Focus.Kind)
	}
	return w.ReadPane(k, w.changed)
}

func (w *Workspace) HandlePointer(v event.Pointer) Command {
	if !w.Settings.Mouse {
		return nil
	}
	w.arrange()
	wheel := v.Button == event.WheelUp || v.Button == event.WheelDown
	if v.Kind != event.Press && !wheel {
		return nil
	}
	if w.Menu != "" {
		if v.Button != event.Left {
			return nil
		}
		menu := w.Bindings.MenuView()
		if i, ok := menu.Hit(v.X, v.Y); ok {
			w.Choice = i
			return w.Bindings.Choose()
		}
		if !menu.Rect.Contains(v.X, v.Y) {
			w.dismissMenu()
		}
		return nil
	}
	if w.SideOverlay() && w.Sidebar != "" && !w.SideRect.Contains(v.X, v.Y) {
		if v.Button == event.Left {
			w.dismissSide()
		}
		return nil
	}
	if w.Wheel(v) || v.Button != event.Left {
		return nil
	}
	if v.Y == 0 {
		if !w.Browser && v.X == w.Width-1 {
			return w.action("quit")
		}
		return w.action(w.Definition.HeaderHit(w.Browser, v.X))
	}
	side := w.SideRect
	if w.Sidebar != "" && v.Y == side.Y+1 && v.X >= side.X+side.W-8 && v.X < side.X+side.W-1 {
		w.dismissSide()
		return nil
	}
	if side.Contains(v.X, v.Y) {
		w.SetFocus(Focus{Kind: "side"})
		w.ManualScroll = false
		row := v.Y - side.Y - 2 + w.Scroll
		if row >= 0 {
			return w.Bindings.ActivateSide(row)
		}
		return nil
	}
	input := w.InputRect
	if input.Contains(v.X, v.Y) {
		if v.Y == input.Y+1 && v.X >= input.X+8 && v.X < input.X+15 {
			return w.action("clear")
		}
		w.SetFocus(Focus{Kind: "input"})
		w.Input.Click(v.X-input.X-1, v.Y-input.Y-2)
		return nil
	}
	for i := range w.Settings.Count {
		r := w.Panes[i].Rect
		if !r.Contains(v.X, v.Y) {
			continue
		}
		w.SetFocus(Focus{"output", i})
		if v.Y != r.Y+1 {
			return nil
		}
		x := v.X - r.X - 1
		if start := controlStart(r.W); w.PhoneOrientation() == "" && start >= 0 && x >= start {
			pos := x - start
			if pos%2 == 0 && pos/2 < len(paneControls) {
				key := paneControls[pos/2]
				if w.Definition.paneControlEnabled(key, w.Settings.Count) {
					return w.action(string(key))
				}
			}
			return nil
		}
		label := fmt.Sprintf("OUTPUT-%d", i+1)
		if w.PhoneOrientation() != "" {
			label = "[" + label + " ▾]"
			if x >= 0 && x < DisplayWidth(label) {
				return w.action("output")
			}
		}
		x -= DisplayWidth(label) + 1
		format := w.Definition.Formats[w.Bindings.Format(i)].Label
		width := DisplayWidth("[" + format + " ▾]")
		if x >= 0 && x < width {
			return w.action("format")
		}
		if w.Definition.hasOutputOptions() && x > width && x < width+1+len("[Options]") {
			return w.action("pane-config")
		}
		return nil
	}
	return nil
}
