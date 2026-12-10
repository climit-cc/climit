// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"github.com/glojurelang/glojure/pkg/lang"

	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/internal/ys"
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

var workspaceAction = ys.Function("climit.input", "workspace-action")

func (w *Workspace) action(name string) Command {
	focusInput := func() { w.SetFocus(Focus{Kind: "input"}) }
	b := &w.Bindings
	functions := lang.NewVector(b.PaneAction, b.EncodeSession, b.ShareSession, b.PaneArgs, b.Format)
	cmd, _ := workspaceAction(w, name, functions, lang.NewVector(w.arrange, w.changed, w.saveSettings,
		focusInput, w.Notice.Show, Batch, OpenBrowser, Command(Quit))).(Command)
	return cmd
}

var keyAction = ys.Function("climit.input", "key-action")

// HandleKey dispatches keyboard input after application-specific dialogs.
func (w *Workspace) HandleKey(k event.Key) Command {
	key := k.String()
	shortcut := ""
	for name, binding := range w.Definition.Shortcuts {
		if key == binding {
			shortcut = name
			break
		}
	}
	op := keyAction(key, w.QuitPending, w.Definition.Shortcuts["quit"], shortcut, w.Menu,
		w.Focus.Kind, w.Sidebar, w.Maximized, w.Definition.hasOutputOptions()).(string)
	w.QuitPending = op == "arm-quit"
	switch op {
	case "quit":
		return w.action("quit")
	case "dismiss-menu":
		w.dismissMenu()
	case "next-choice", "previous-choice":
		count := len(w.Bindings.MenuView().Choices)
		if count > 0 {
			delta := 1
			if op == "previous-choice" {
				delta = -1
			}
			w.Choice = (w.Choice + count + delta) % count
		}
	case "choose":
		return w.Bindings.Choose()
	case "next-focus", "previous-focus":
		w.Navigate(op == "previous-focus")
	case "page-up":
		w.Page(-1)
	case "page-down":
		w.Page(1)
	case "restore-layout":
		w.Maximized = false
		w.arrange()
	case "dismiss-side":
		w.dismissSide()
	case "output-options":
		return w.action("pane-config")
	case "shortcut":
		return w.action(shortcut)
	case "side-up", "side-down":
		delta := 1
		if op == "side-up" {
			delta = -1
		}
		w.ManualScroll = false
		if w.Sidebar == "help" {
			w.Scroll += delta
		} else {
			w.Bindings.MoveSide(delta)
		}
	case "activate-side":
		return w.Bindings.ActivateSide(-1)
	case "activate-focus":
		return w.action(w.Focus.Kind)
	case "read-pane":
		return w.ReadPane(k, w.changed)
	}
	return nil
}

var pointerHit = ys.Function("climit.input", "pointer-hit")
var outputHit = ys.Function("climit.input", "output-hit")

func rectVector(r Rect) *lang.Vector { return lang.NewVector(r.X, r.Y, r.W, r.H) }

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
	outputs := make([]any, w.Settings.Count)
	for i := range outputs {
		outputs[i] = rectVector(w.Panes[i].Rect)
	}
	hit := pointerHit(v.X, v.Y, w.Width, w.Browser, w.Sidebar != "",
		rectVector(w.SideRect), w.Scroll, rectVector(w.InputRect), lang.NewVector(outputs...))
	if hit == nil {
		return nil
	}
	switch kind := ys.Item(hit, 0).(string); kind {
	case "quit", "clear":
		return w.action(kind)
	case "header":
		return w.action(w.Definition.HeaderHit(w.Browser, v.X))
	case "dismiss-side":
		w.dismissSide()
	case "side":
		w.SetFocus(Focus{Kind: "side"})
		w.ManualScroll = false
		if row := ys.Int(ys.Item(hit, 1)); row >= 0 {
			return w.Bindings.ActivateSide(row)
		}
	case "input":
		w.SetFocus(Focus{Kind: "input"})
		w.Input.Click(ys.Int(ys.Item(hit, 1)), ys.Int(ys.Item(hit, 2)))
	case "output":
		slot := ys.Int(ys.Item(hit, 1))
		width := w.Panes[slot].Rect.W
		w.SetFocus(Focus{"output", slot})
		if !ys.Item(hit, 3).(bool) {
			return nil
		}
		label := fmt.Sprintf("OUTPUT-%d", slot+1)
		phone := w.PhoneOrientation() != ""
		if phone {
			label = "[" + label + " ▾]"
		}
		format := w.Definition.Formats[w.Bindings.Format(slot)].Label
		action := outputHit(ys.Item(hit, 2), phone, controlStart(width), paneControls,
			enabledPaneControls(w.Settings.Count, w.Definition.MaxOutputs),
			DisplayWidth(label), DisplayWidth("["+format+" ▾]"), w.Definition.hasOutputOptions())
		if action != nil {
			return w.action(action.(string))
		}
	}
	return nil
}
