// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "github.com/climit-cc/climit/event"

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
	focus := Focus{Kind: "output", Slot: w.Active}
	if w.Sidebar == "help" {
		if w.Focus.Kind != "side" {
			focus = w.Focus
		} else if w.helpReturnFocus.Kind != "" && w.helpReturnFocus.Slot < w.Settings.Count {
			focus = w.helpReturnFocus
		}
		w.helpReturnFocus = Focus{}
	}
	w.Sidebar = ""
	w.SetFocus(focus)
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
	case "about":
		w.openAbout()
	case "main-menu":
		return w.openMainMenu()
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
	case "tab", "insert-tab":
		if name == "insert-tab" {
			w.SetFocus(Focus{Kind: "input"})
		}
		if w.Focus.Kind == "input" {
			w.Input.InsertString("\t")
			return w.changed()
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
	case "undo", "redo":
		step := w.Input.Undo
		if name == "redo" {
			step = w.Input.Redo
		}
		if step() {
			if w.Focus.Kind != name {
				w.SetFocus(Focus{Kind: "input"})
			}
			return w.changed()
		}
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
		return w.copyPaneAndConfirmQuit()
	}
	clearPending := w.confirmNotice.Text != "" && !w.QuitPending
	w.cancelConfirmation()
	if key == "ctrl+c" || key == w.Definition.Shortcuts["quit"] {
		return w.action("quit")
	}
	if key == "ctrl+space" {
		if w.Menu != "main" {
			w.dismissMenu()
			return w.action("main-menu")
		}
		return nil
	}
	if w.Menu == "main" {
		return w.mainMenuKey(key)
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
	case "ctrl+o":
		if w.Focus.Kind == "input" {
			if w.Browser && w.Host != nil && w.Host.OpenFocusedText != nil {
				w.Host.OpenFocusedText()
				return nil
			}
			if !w.Browser {
				return w.chooseMainMenu(menuOpen)
			}
		}
	case "ctrl+s":
		return w.saveFocusedText()
	case "tab", "shift+tab":
		w.Navigate(key == "shift+tab")
		return nil
	case "pgup":
		w.Page(-1)
		return nil
	case "pgdown":
		w.Page(1)
		return nil
	case "home", "end":
		w.scrollPaneToEdge(key == "end")
		return nil
	case "esc":
		if w.Sidebar == "help" {
			w.dismissSide()
		} else if w.Maximized {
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
		if name == "clear" && !clearPending {
			if w.Sidebar != "" && w.SideOverlay() {
				w.dismissSide()
			}
			w.SetFocus(Focus{Kind: "input"})
			return confirmNoticeCommand(w.confirmNotice.Show(
				"INPUT Focused. Press " + shortcutLabel(key) + " again to Clear."))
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

func (w *Workspace) headerActionAt(x int) string {
	if !w.Browser && x == w.Width-1 {
		return "quit"
	}
	return w.Definition.HeaderHit(w.Browser, x)
}

func (w *Workspace) inputActionAt(x, y int) (string, bool) {
	r := w.InputRect
	if r.H < 3 || y != r.Y+1 || !r.Contains(x, y) {
		return "", false
	}
	column := x - r.X - 1
	hit, enabled := "", false
	w.inputControls().each(r.W, func(x int, label, action string, active bool) {
		if column >= x && column < x+DisplayWidth(label) {
			hit, enabled = action, active
		}
	})
	return hit, enabled
}

func (w *Workspace) sideCloseAt(x, y int) bool {
	r := w.SideRect
	column := r.X + 1 + sideCloseColumn(r.W)
	return w.Sidebar != "" && r.H >= 3 && y == r.Y+1 &&
		x >= column && x < min(column+len("[Close]"), r.X+r.W-1)
}

func (w *Workspace) outputActionAt(slot, x, y int) (string, bool) {
	r := w.Panes[slot].Rect
	if r.H < 3 || y != r.Y+1 || !r.Contains(x, y) {
		return "", false
	}
	column := x - r.X - 1
	format := w.Definition.Formats[w.Bindings.Format(slot)].Label
	hit, enabled := "", false
	w.Definition.outputHeading(slot, w.Settings.Count, r.W, format,
		w.PhoneOrientation() != "", func(x int, label, action string, active bool) {
			if column >= x && column < x+DisplayWidth(label) {
				hit, enabled = action, active
			}
		})
	return hit, enabled
}

func (w *Workspace) hoverAction(v event.Pointer) (Focus, bool) {
	if v.Button != event.NoButton || !w.Settings.Mouse || w.Menu != "" ||
		w.Modal != "" || w.Transfer != nil || w.textFile != nil || w.Invalid != "" || w.Editing ||
		(w.Sidebar != "" && w.SideOverlay() && !w.SideRect.Contains(v.X, v.Y)) {
		return Focus{}, false
	}
	if v.Y == 0 && v.X >= 0 && v.X < w.Width {
		action := w.headerActionAt(v.X)
		return Focus{Kind: action}, action != ""
	}
	if w.sideCloseAt(v.X, v.Y) {
		return Focus{Kind: "close-side"}, true
	}
	if !w.SideRect.Contains(v.X, v.Y) {
		if action, enabled := w.inputActionAt(v.X, v.Y); action != "" {
			return Focus{Kind: action}, enabled
		}
		for i := range w.Settings.Count {
			if action, enabled := w.outputActionAt(i, v.X, v.Y); action != "" {
				return Focus{action, i}, enabled
			}
		}
	}
	return Focus{}, false
}

func (w *Workspace) pointerHovered() bool { return w.hover.Kind != "" && w.Settings.Mouse }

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
		if w.Menu == "main" {
			if i, ok := w.mainMenuView().Hit(v.X, v.Y); ok {
				return w.chooseMainMenu(w.taskMenuItems()[i].id)
			}
			w.Menu = ""
			w.restoreTextPane()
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
		return w.action(w.headerActionAt(v.X))
	}
	side := w.SideRect
	if w.sideCloseAt(v.X, v.Y) {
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
		if action, enabled := w.inputActionAt(v.X, v.Y); enabled {
			return w.pressInputButton(action)
		}
		w.SetFocus(Focus{Kind: "input"})
		w.Input.Click(v.X-input.X-1, v.Y-input.Y-2)
		return nil
	}
	for i := range w.Settings.Count {
		if !w.Panes[i].Rect.Contains(v.X, v.Y) {
			continue
		}
		w.SetFocus(Focus{"output", i})
		if action, enabled := w.outputActionAt(i, v.X, v.Y); enabled {
			return w.action(action)
		}
		return nil
	}
	return nil
}
