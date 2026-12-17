// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	climit "github.com/climit-cc/climit"
	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/examples/text"
	"github.com/climit-cc/climit/profile"
)

func fixture(t *testing.T) *profile.Application {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	p, err := text.Profile()
	if err != nil {
		t.Fatal(err)
	}
	w, err := p.Open(p.NewInput(), profile.Options{OutputFormats: []string{"plain", "upper", "plain", "upper", "plain", "upper"}})
	if err != nil {
		t.Fatal(err)
	}
	w.Settings.Count = 1
	w.Width, w.Height = 300, 60
	w.Geometry(w.Bindings.SideRows)
	t.Cleanup(w.StopPanes)
	return w
}

func TestStartupInputStartsAtFirstLine(t *testing.T) {
	w := fixture(t)
	w.Settings.Live = false
	input := "FIRST LINE\n" + strings.Repeat("more lines\n", 50)
	w.Input.SetValue(input)
	w.Init()
	w.Handle(event.Size{Width: 100, Height: 18})
	if w.Input.Line() != 0 || !strings.Contains(climit.PlainText(w.Input.View()), "FIRST LINE") {
		t.Fatal("startup input is scrolled below line one")
	}
	if w.Input.Value() != input {
		t.Fatal("startup changed input")
	}
}

func TestHeaderHoverDoesNotActivateControls(t *testing.T) {
	w := fixture(t)
	w.PanePending = true
	var column int
	for w.Definition.HeaderHit(false, column) != "main-menu" {
		column++
		if column == w.Width {
			t.Fatal("application menu button is missing")
		}
	}
	hover := event.Pointer{Kind: event.Motion, X: column}
	before := w.Screen().Content
	w.Handle(hover)
	after := w.Screen().Content
	if before == after || climit.PlainText(before) != climit.PlainText(after) {
		t.Fatal("hover should only change the button styling")
	}
	if !w.PanePending || w.Sidebar != "" {
		t.Fatal("hover changed the pending pane shortcut or opened a panel")
	}
	w.Handle(event.Blur{})
	if w.Screen().Content != before {
		t.Fatal("terminal focus loss left the hover active")
	}
	w.Settings.Mouse = false
	w.Handle(hover)
	if w.Screen().Content != before {
		t.Fatal("hover changed the screen with mouse disabled")
	}
}

func TestOutputHeadingHover(t *testing.T) {
	w := fixture(t)
	w.Settings.Count = 2
	before := w.Screen().Content
	first := w.Panes[0].Rect
	second := w.Panes[1].Rect
	for _, pane := range []climit.Rect{first, second} {
		y := pane.Y + 1
		row := strings.Split(climit.PlainText(before), "\n")[y]
		heading := ansi.Cut(row, pane.X, pane.X+pane.W)
		if !strings.Contains(heading, "[≡] [") {
			t.Fatalf("options menu should precede the format selector in %q", heading)
		}
		for _, label := range []string{" ▾]", "[≡]", "<", ">", "+", "X"} {
			start := strings.Index(heading, label)
			if start < 0 {
				t.Fatalf("missing %q in output heading %q", label, heading)
			}
			x := pane.X + climit.DisplayWidth(heading[:start])
			w.Handle(event.Pointer{Kind: event.Motion, X: x, Y: y})
			after := w.Screen().Content
			if after == before || climit.PlainText(after) != climit.PlainText(before) {
				t.Fatalf("hovering %q at %d,%d in %q should only change its styling (unchanged=%t)",
					label, x, y, heading, after == before)
			}
			w.Handle(event.Pointer{Kind: event.Motion, X: x, Y: y + 1})
			if w.Screen().Content != before {
				t.Fatalf("moving away from %q should clear the hover", label)
			}
		}
	}
	if w.Focus.Kind != "input" || w.Active != 0 || w.Menu != "" || w.Sidebar != "" {
		t.Fatal("hover changed focus or opened a panel")
	}
	w.Settings.Count = 1
	before = w.Screen().Content
	r := w.Panes[0].Rect
	w.Handle(event.Pointer{Kind: event.Motion, X: r.X + r.W - 3, Y: r.Y + 1})
	if w.Screen().Content != before {
		t.Fatal("disabled remove button responds to hover")
	}
}

func TestEditorReturnRestoresMouse(t *testing.T) {
	for _, kind := range []string{"input unchanged", "input changed", "input failed", "input missing", "config valid", "config invalid", "config failed"} {
		t.Run(kind, func(t *testing.T) {
			w := fixture(t)
			w.Settings.Live = false
			if err := w.SaveSession(); err != nil {
				t.Fatal(err)
			}
			w.EditorPath = "editor-input.yaml"
			input := w.Input.Value()
			if kind == "input changed" {
				input = "changed: true\n"
			}
			if kind != "input missing" {
				if err := os.WriteFile(w.EditorPath, []byte(input), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			result := climit.EditorResult{Config: strings.HasPrefix(kind, "config")}
			if strings.HasSuffix(kind, "failed") {
				result.Err = os.ErrPermission
			}
			if kind == "config invalid" {
				if err := os.WriteFile(w.SessionPath, []byte("outputs: [invalid]"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			w.Handle(result)
			if !w.Screen().Mouse {
				t.Fatal("mouse reporting not restored in view")
			}
		})
	}
}

func TestEveryPaneScrolls(t *testing.T) {
	w := fixture(t)
	w.Definition.Help = strings.Repeat("scrollable help\n", 100)
	w.Width = 120
	w.Height = 12
	content := "FIRST\n" + strings.Repeat("middle\n", 40) + "LAST"
	w.Input.SetValue(content)
	w.Input.GotoTop()
	w.Panes[0].View.SetContent(content)
	w.Screen()
	wheel := func(r climit.Rect) {
		for range 20 {
			w.Handle(event.Pointer{Kind: event.Wheel, X: r.X + 1, Y: r.Y + 2, Button: event.WheelDown})
			w.Screen()
		}
	}
	wheel(w.InputRect)
	if !strings.Contains(climit.PlainText(w.Input.View()), "LAST") {
		t.Fatal("input wheel did not scroll")
	}
	w.Handle(nil)
	if !strings.Contains(climit.PlainText(w.Input.View()), "LAST") {
		t.Fatal("input scroll snapped back")
	}
	wheel(w.Panes[0].Rect)
	if !strings.Contains(w.Panes[0].View.View(), "LAST") {
		t.Fatal("output wheel did not scroll")
	}
	for _, side := range []string{"global", "output", "help"} {
		w.Sidebar = side
		w.Scroll = 0
		w.ManualScroll = false
		w.SetFocus(climit.Focus{Kind: "side"})
		w.Screen()
		wheel(w.SideRect)
		if w.Scroll == 0 {
			t.Fatalf("%s sidebar did not scroll", side)
		}
		before := w.Scroll
		w.Handle(event.Key{Code: event.KeyPgUp})
		w.Screen()
		if w.Scroll >= before {
			t.Fatalf("%s Page Up did not scroll", side)
		}
		w.Handle(event.Key{Code: event.KeyPgDown})
		w.Screen()
		if w.Scroll == 0 {
			t.Fatalf("%s Page Down did not scroll", side)
		}
	}
	if w.Input.Value() != content {
		t.Fatal("scroll changed input")
	}
}

func TestConditionalPaneScrollbars(t *testing.T) {
	w := fixture(t)
	w.Height = 12
	if w.Input.Prompt != "" {
		t.Fatal("input prompt still resembles a scrollbar")
	}
	if strings.Contains(climit.PlainText(w.Screen().Content), "┃") {
		t.Fatal("short panes show a scrollbar")
	}
	w.Input.SetValue(strings.Repeat("line\n", 40))
	w.Input.GotoTop()
	w.Panes[0].View.SetContent(strings.Repeat("result\n", 40))
	view := strings.Split(climit.PlainText(w.Screen().Content), "\n")
	for _, r := range []climit.Rect{w.InputRect, w.Panes[0].Rect} {
		if []rune(view[r.Y+2])[r.X+r.W-2] != '┃' {
			t.Fatal("overflowing pane lacks a right-edge scrollbar")
		}
	}
	w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
	if !w.Maximized || w.InputRect.W != w.Width {
		t.Fatal("Ctrl-X did not maximize input")
	}
	w.Handle(event.Key{Code: event.KeyEnter})
	if !w.Maximized {
		t.Fatal("Enter should not toggle maximization")
	}
	w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
	if w.Maximized {
		t.Fatal("Ctrl-X did not restore layout")
	}
}

func TestHelpExternalEditor(t *testing.T) {
	w := fixture(t)
	w.OpenSide("help")
	expected := strings.Join(w.Bindings.SideRows(), "\n") + "\n"
	cmd := w.Handle(event.Key{Code: 'v', Mod: event.ModCtrl})
	if cmd == nil {
		t.Fatal("Help editor did not launch")
	}
	path := w.EditorPath
	t.Cleanup(func() { os.Remove(path) })
	data, err := os.ReadFile(path)
	if err != nil || string(data) != expected {
		t.Fatal("editor did not receive complete Help text")
	}
	if err = os.WriteFile(path, []byte("modified help"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.Handle(climit.EditorResult{DiscardPath: path})
	if !w.Screen().Mouse {
		t.Fatal("mouse not restored")
	}
	if strings.Join(w.Bindings.SideRows(), "\n")+"\n" != expected {
		t.Fatal("Help text changed")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("temporary Help file retained")
	}
}

func TestCommandPopupClosesOnAnyKey(t *testing.T) {
	for _, key := range []event.Key{
		{Text: "a"},
		{Code: event.KeyEnter},
		{Code: event.KeyEscape},
		{Code: 'q', Mod: event.ModCtrl},
		{Code: 'c', Mod: event.ModCtrl},
	} {
		w := fixture(t)
		w.Modal = "./go-yaml -y"
		input := w.Input.Value()
		if !strings.Contains(w.Screen().Content, "[Close]") {
			t.Fatal("missing dismissal hint")
		}
		cmd := w.Handle(key)
		if w.Modal != "" || cmd != nil || w.QuitPending {
			t.Fatalf("key %s did not just dismiss popup", key.String())
		}
		if w.Input.Value() != input {
			t.Fatal("dismissal key edited input")
		}
	}
}

func TestSuspendAndResume(t *testing.T) {
	w := fixture(t)
	before := w.Input.Value()
	w.QuitPending = true
	cmd := w.Handle(event.Key{Code: 'z', Mod: event.ModCtrl})
	if cmd == nil {
		t.Fatal("Ctrl-Z did not suspend")
	}
	if !event.IsSuspend(cmd()) {
		t.Fatal("Ctrl-Z did not return a suspend command")
	}
	if w.QuitPending || w.Input.Value() != before {
		t.Fatal("suspend changed input or retained quit confirmation")
	}
	for _, mouse := range []bool{false, true} {
		w.Settings.Mouse = mouse
		w.Handle(event.Resume{})
		if w.Screen().Mouse != mouse {
			t.Fatal("resume did not restore mouse preference")
		}
	}
}

func TestSuspendFromCommandPopup(t *testing.T) {
	w := fixture(t)
	input := w.Input.Value()
	w.ShowCLICommand()
	if w.Modal == "" {
		t.Fatal("command preview did not open")
	}
	complete := w.CopyText(climit.CopyCommand, w.Modal, func(string) error { return nil })()
	cmd := w.Handle(event.Key{Code: 'z', Mod: event.ModCtrl})
	if cmd == nil {
		t.Fatal("Ctrl-Z only closed the popup instead of suspending")
	}
	if !event.IsSuspend(cmd()) {
		t.Fatal("Ctrl-Z did not suspend from command popup")
	}
	if w.Modal != "" {
		t.Fatal("suspending did not dismiss popup and invalidate callbacks")
	}
	w.Handle(complete)
	w.Handle(event.Resume{})
	if w.Modal != "" || w.Input.Value() != input {
		t.Fatal("resume changed input or reopened command popup")
	}
}

func TestOptionsShortcutUsesFocusedPane(t *testing.T) {
	w := fixture(t)
	w.Settings.Count = 2
	for _, kind := range []string{"output", "format", "pane-config"} {
		w.SetFocus(climit.Focus{Kind: kind, Slot: 1})
		w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
		if w.Sidebar != "output" || w.Active != 1 || w.Focus.Kind != "side" {
			t.Fatalf("%s did not open output 2 options", kind)
		}
		w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
		if w.Sidebar != "" || w.Focus != (climit.Focus{Kind: "output", Slot: 1}) {
			t.Fatal("Ctrl-O did not close output options")
		}
	}
	w.SetFocus(climit.Focus{Kind: "input"})
	w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
	if w.Sidebar != "" || !strings.Contains(climit.PlainText(w.Screen().Content), "Open file:") {
		t.Fatal("Ctrl-O on Input did not open the file dialog")
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	w.SetFocus(climit.Focus{Kind: "main-menu"})
	w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
	if w.Sidebar != "global" {
		t.Fatal("Ctrl-O on the header did not open global options")
	}
	w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
	if w.Sidebar != "" {
		t.Fatal("global options did not toggle closed")
	}
}

func TestOutputToInput(t *testing.T) {
	for _, live := range []bool{false, true} {
		for _, key := range []event.Key{{Code: 'g', Mod: event.ModCtrl}} {
			for _, raw := range []string{"", "name: value\nlist:\n- one\n- two\n"} {
				w := fixture(t)
				w.Settings.Live = live
				w.Settings.Count = 2
				w.Input.SetValue("old input")
				w.Panes[0].SetContent("wrong output")
				w.Panes[1].SetContent(raw)
				w.SetFocus(climit.Focus{Kind: "output", Slot: 1})
				revision := w.Revision
				cmd := w.Handle(key)
				if w.Input.Value() != raw || w.Focus.Kind != "input" {
					t.Fatal("output was not copied and focused", w.Input.Value())
				}
				if cmd == nil || w.Revision != revision+1 {
					t.Fatal("input change was not scheduled")
				}
				for i := range 2 {
					if w.Panes[i].Status != "Stale" {
						t.Fatal("output not marked stale")
					}
				}
				run := w.Handle(climit.InputRevision(w.Revision))
				if (run != nil) != live {
					t.Fatal("live/manual run behavior changed")
				}
				w.StopPanes()
			}
		}
	}
}

func TestOutputToInputNavigation(t *testing.T) {
	for _, focus := range []string{"input", "format", "pane-config", "output"} {
		w := fixture(t)
		w.Input.SetValue("keep input")
		w.Panes[0].SetContent("output")
		w.SetFocus(climit.Focus{Kind: focus, Slot: 0})
		key := event.Key{Code: event.KeyTab}
		if focus == "output" {
			key.Mod = event.ModShift
		}
		w.Handle(key)
		if w.Input.Value() != "keep input" || w.Focus.Kind == focus {
			t.Fatal("navigation changed", focus, w.Focus)
		}
	}
	for _, overlay := range []string{"modal", "menu"} {
		w := fixture(t)
		w.Input.SetValue("keep input")
		w.Panes[0].SetContent("output")
		w.SetFocus(climit.Focus{Kind: "output", Slot: 0})
		if overlay == "modal" {
			w.Modal = "message"
		} else {
			w.Menu = "count"
		}
		w.Handle(event.Key{Code: 'g', Mod: event.ModCtrl})
		if w.Input.Value() != "keep input" {
			t.Fatal("copied through overlay", overlay)
		}
	}
}

func TestControlTInsertsHardTab(t *testing.T) {
	w := fixture(t)
	w.Input.SetValue("ab")
	w.Input.SetCursor(1)
	w.SetFocus(climit.Focus{Kind: "input"})
	revision := w.Revision
	cmd := w.Handle(event.Key{Code: 't', Mod: event.ModCtrl})
	if w.Input.Value() != "a\tb" || cmd == nil || w.Revision != revision+1 {
		t.Fatal("hard tab was not inserted", w.Input.Value())
	}
	w.Handle(event.Key{Text: string('x')})
	if w.Input.Value() != "a\txb" {
		t.Fatal("cursor did not advance past tab", w.Input.Value())
	}
	w.Handle(event.Key{Code: event.KeyTab})
	if w.Focus.Kind != "output" || w.Input.Value() != "a\txb" {
		t.Fatal("Tab navigation changed")
	}
	w.Handle(event.Key{Code: 't', Mod: event.ModCtrl})
	if w.Input.Value() != "a\txb" {
		t.Fatal("Ctrl-T changed input from output")
	}
	w.SetFocus(climit.Focus{Kind: "input"})
	w.Menu = "count"
	w.Handle(event.Key{Code: 't', Mod: event.ModCtrl})
	if w.Input.Value() != "a\txb" {
		t.Fatal("Ctrl-T inserted through menu")
	}
}

func TestPanePrefixFocus(t *testing.T) {
	for _, sidebar := range []string{"help", "global", "output"} {
		for pane := 0; pane <= 6; pane++ {
			w := fixture(t)
			w.Settings.Count = 6
			w.OpenSide(sidebar)
			before := w.Input.Value()
			w.Handle(event.Key{Code: 'p', Mod: event.ModCtrl})
			if !w.PanePending {
				t.Fatal("prefix not active")
			}
			w.Handle(event.Key{Text: string(rune('0' + pane))})
			want := climit.Focus{Kind: "input"}
			if pane > 0 {
				want = climit.Focus{Kind: "output", Slot: pane - 1}
			}
			if w.Focus != want || w.PanePending || w.Input.Value() != before {
				t.Fatal(sidebar, pane, w.Focus)
			}
		}
	}
	w := fixture(t)
	w.Settings.Count = 1
	w.SetFocus(climit.Focus{Kind: "input"})
	w.Input.SetValue("")
	for _, key := range []event.Key{
		{Code: event.KeyEscape},
		{Text: string('6')},
	} {
		w.Handle(event.Key{Code: 'p', Mod: event.ModCtrl})
		w.Handle(key)
		if w.PanePending || w.Focus.Kind != "input" || w.Input.Value() != "" {
			t.Fatal("cancellation or missing output changed input")
		}
	}
	w.Handle(event.Key{Code: 'p', Mod: event.ModCtrl})
	w.Handle(event.Key{Text: string('x')})
	if w.PanePending || w.Input.Value() != "x" {
		t.Fatal("normal key swallowed")
	}
	w.Menu = "count"
	w.Handle(event.Key{Code: 'p', Mod: event.ModCtrl})
	if w.PanePending {
		t.Fatal("prefix activated inside menu")
	}
}

func TestControlVEditsFocusedPane(t *testing.T) {
	for _, key := range []event.Key{{Code: 'v', Mod: event.ModCtrl}} {
		w := fixture(t)
		w.SetFocus(climit.Focus{Kind: "input"})
		w.Input.SetValue("first\noriginal\tinput\nlast\n")
		w.Input.GotoTop()
		w.Input.Handle(event.Key{Code: event.KeyDown})
		w.Input.SetCursor(3)
		cmd := w.Handle(key)
		if cmd == nil || w.EditorPath == "" {
			t.Fatal("input editor not launched")
		}
		edited := "first\nedited\tinput\nlast\n"
		if err := os.WriteFile(w.EditorPath, []byte(edited), 0o600); err != nil {
			t.Fatal(err)
		}
		path := w.EditorPath
		w.Handle(climit.EditorResult{})
		if w.Input.Value() != edited {
			t.Fatal("input not imported")
		}
		if w.Input.Line() != 1 || w.Input.Column() != 3 {
			t.Fatalf("cursor after editing = %d:%d, want 1:3", w.Input.Line(), w.Input.Column())
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("temporary input retained")
		}
		w.EditorPath = ""
		w.OpenSide("output")
		cmd = w.Handle(key)
		if cmd == nil || !w.Editing || w.EditorPath != "" {
			t.Fatal("Options did not open session")
		}
		w.Handle(climit.EditorResult{Config: true})
		w.SetFocus(climit.Focus{Kind: "output"})
		cmd = w.Handle(key)
		if cmd == nil || w.EditorPath == "" || w.Editing {
			t.Fatal("output did not open snapshot")
		}
		w.Handle(climit.EditorResult{DiscardPath: w.EditorPath})
	}
}

func TestCommandCloseClick(t *testing.T) {
	w := fixture(t)
	w.Modal = "./go-yaml -y"
	view := climit.PlainText(w.Screen().Content)
	for y, line := range strings.Split(view, "\n") {
		if x := strings.Index(line, "[Close]"); x >= 0 {
			x = climit.DisplayWidth(line[:x])
			w.Handle(event.Pointer{Kind: event.Press, X: x + 2, Y: y, Button: event.Left})
			if w.Modal != "" {
				t.Fatal("close did not dismiss")
			}
			return
		}
	}
	t.Fatal("missing Close")
}

func TestCopySettingsButtonAndModal(t *testing.T) {
	w := fixture(t)
	w.OpenSide("output")
	indices := w.OutputPanel(false).Controls
	previous := -1
	for _, index := range indices {
		row := w.OutputPanel(false).Position(index)
		if row <= previous {
			t.Fatal("navigation differs from display order", index, row)
		}
		previous = row
	}
	idx := indices[len(indices)-3]
	w.Panes[w.Active].SelectedControl = idx
	w.Handle(event.Key{Code: event.KeyDown})
	row := w.OutputPanel(false).Position(w.OutputPanel(false).FieldID("copy", 0))
	if !strings.Contains(climit.PlainText(w.Bindings.SideRows()[row]), "› [Copy Settings]") ||
		w.Bindings.SideRows()[row+1] != "" ||
		!strings.Contains(climit.PlainText(w.Bindings.SideRows()[row+2]), "[Reset Output Options]") {
		t.Fatal(w.Bindings.SideRows())
	}
	w.Handle(event.Key{Code: event.KeyEnter})
	view := climit.PlainText(w.Screen().Content)
	if w.Transfer == nil || !strings.Contains(view, "Copy Settings for OUTPUT-1") ||
		!strings.Contains(view, "[↑]") || !strings.Contains(view, "[<] [>] [X]") {
		t.Fatal("Copy Settings did not overlay the workspace")
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	if w.Transfer != nil || w.Panes[0].SelectedControl != w.OutputPanel(false).FieldID("copy", 0) || w.Notice.Text != "" {
		t.Fatal("modal did not restore focus")
	}
	w.Handle(event.Pointer{Kind: event.Press, X: w.SideRect.X + 4, Y: w.SideRect.Y + 2 + row - w.Scroll, Button: event.Left})
	if w.Transfer == nil {
		t.Fatal("mouse did not open modal")
	}
	w.Handle(event.Pointer{Kind: event.Press, X: 0, Y: 0, Button: event.Left})
	if w.Transfer != nil {
		t.Fatal("outside click did not dismiss modal")
	}
}

func TestBrowserGlobalOptions(t *testing.T) {
	w := fixture(t)
	w.SetHost(&climit.BrowserHost{Save: func([]byte) error { return nil }})
	w.Settings.Live = false
	w.Settings.Mouse = false
	w.SyncSession()
	if !w.Settings.Live || !w.Settings.Mouse {
		t.Fatal("browser settings must enable live processing and mouse support")
	}
	w.Sidebar = "global"
	rows := strings.Join(w.Bindings.SideRows(), "\n")
	if strings.Contains(rows, "Live run") || strings.Contains(rows, "Mouse support") {
		t.Fatal("browser shows terminal-only switches")
	}
	if strings.Contains(rows, "Output panes") {
		t.Fatal("desktop shows count selector")
	}
	w.GlobalRow = 0
	w.ActivateSide()
	if w.Menu != "layout" {
		t.Fatal("first desktop option must select layout")
	}
	w.Orientation = func() string { return "portrait" }
	w.ActivateSide()
	if w.Menu != "count" {
		t.Fatal("first browser option must select output count")
	}
	w.GlobalRow = 1
	w.ActivateSide()
	if w.Menu != "layout" {
		t.Fatal("second browser option must select layout")
	}
}

func TestBrowserPhoneLayout(t *testing.T) {
	w := fixture(t)
	w.SetHost(&climit.BrowserHost{})
	w.Settings.Count = 2
	count := w.Settings.Count
	layout := w.Settings.Layout
	w.Width, w.Height = 44, 48
	w.Geometry(w.Bindings.SideRows)
	if w.InputRect.W != 44 || w.Panes[0].Rect.W != 44 || w.Panes[0].Rect.Y <= w.InputRect.Y {
		t.Fatal("phone should stack input and first output")
	}
	for _, pane := range w.Panes[1:] {
		if pane.Rect.W != 0 {
			t.Fatal("extra output visible on phone")
		}
	}
	for _, side := range []string{"global", "help", "output"} {
		w.OpenSide(side)
		if w.SideRect.W != 44 || w.InputRect.W != 0 {
			t.Fatal("sidebar must fill phone")
		}
		w.Handle(event.Pointer{Kind: event.Press, X: w.SideRect.X + w.SideRect.W - 5, Y: w.SideRect.Y + 1, Button: event.Left})
		if w.Sidebar != "" || w.InputRect.W != 44 {
			t.Fatal("close should restore panes")
		}
	}
	w.Width, w.Height = 160, 40
	w.Geometry(w.Bindings.SideRows)
	if w.Settings.Count != count || w.Settings.Layout != layout || w.Panes[1].Rect.W == 0 {
		t.Fatal("desktop configuration was not preserved")
	}
}

func TestWorkspaceCommandUsesLastActiveOutput(t *testing.T) {
	w := fixture(t)
	w.Settings.Count = 6

	w.SyncSession()
	w.SetFocus(climit.Focus{Kind: "output", Slot: 4})
	w.SetFocus(climit.Focus{Kind: "input"})
	cmd := w.ShowCLICommand()
	if cmd == nil || !strings.Contains(w.Modal, " --plain") || !strings.HasPrefix(w.ModalTitle, "Run OUTPUT-5 as CLI.") {
		t.Fatalf("wrong command: %s / %s", w.ModalTitle, w.Modal)
	}
	complete := w.CopyText(climit.CopyCommand, w.Modal, func(string) error { return nil })()
	w.Handle(complete)
	if w.ModalTitle != "Run OUTPUT-5 as CLI. Cmd copied to clipboard." {
		t.Fatal(w.ModalTitle)
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	w.Handle(complete)
	if w.Modal != "" {
		t.Fatal("late clipboard callback reopened modal")
	}
	w.OpenSide("global")
	w.Menu = "count"
	w.Choice = 1
	w.SelectMenu()
	if w.Sidebar != "global" || w.Active != 1 || w.Focus.Kind != "side" {
		t.Fatal("count change closed global config")
	}
	w.Handle(event.Key{Code: 'c', Mod: event.ModCtrl})
	if !w.QuitPending {
		t.Fatal("quit did not prompt")
	}
	w.Handle(event.Key{Code: event.KeyTab})
	if w.QuitPending {
		t.Fatal("navigation did not cancel quit")
	}
}

func TestMouseSupportToggle(t *testing.T) {
	w := fixture(t)
	w.Sidebar = "global"
	panel := w.GlobalPanel()
	for index, field := range []string{"layout", "input-icons", "layover", "mouse", "live", "reset"} {
		id := panel.FieldID(field, 0)
		if id < 0 || panel.Position(id) != 2*index {
			t.Fatalf("expected %s at global options row %d", field, 2*index)
		}
	}
	w.GlobalRow = panel.FieldID("mouse", 0)
	w.SetFocus(climit.Focus{Kind: "side"})
	w.ActivateSide()
	if w.Settings.Mouse || w.Screen().Mouse {
		t.Fatal("mouse reporting not disabled")
	}
	data, err := os.ReadFile(w.SessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Bindings.LoadSession(data); err != nil || w.Settings.Mouse {
		t.Fatal("disabled setting not persisted")
	}
	w.Handle(event.Pointer{Kind: event.Press, X: 20, Y: 0, Button: event.Left})
	if w.Sidebar != "global" {
		t.Fatal("disabled mouse event changed UI")
	}
	w.Handle(climit.EditorResult{Config: true, Err: os.ErrPermission})
	if w.Screen().Mouse {
		t.Fatal("editor return enabled disabled mouse")
	}
	w.Invalid = ""
	w.Handle(event.Key{Code: event.KeyEnter})
	if !w.Settings.Mouse || !w.Screen().Mouse {
		t.Fatal("keyboard could not re-enable mouse")
	}
	old := strings.Replace(string(data), "mouse: false\n", "", 1)
	if err = w.Bindings.LoadSession([]byte(old)); err != nil || !w.Settings.Mouse {
		t.Fatal("older sessions should enable mouse")
	}
}

func TestClosingHelpRestoresFocus(t *testing.T) {
	for _, tc := range []struct {
		name      string
		focus     climit.Focus
		maximized bool
		dismiss   event.Key
	}{
		{"input with Escape", climit.Focus{Kind: "input"}, false, event.Key{Code: event.KeyEscape}},
		{"maximized input with Escape", climit.Focus{Kind: "input"}, true, event.Key{Code: event.KeyEscape}},
		{"input with Ctrl-H", climit.Focus{Kind: "input"}, false, event.Key{Code: 'h', Mod: event.ModCtrl}},
		{"second output with Escape", climit.Focus{Kind: "output", Slot: 1}, false, event.Key{Code: event.KeyEscape}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := fixture(t)
			w.Settings.Count = 2
			w.Maximized = tc.maximized
			w.SetFocus(tc.focus)
			w.Handle(event.Key{Code: 'h', Mod: event.ModCtrl})
			if w.Sidebar != "help" || w.Focus.Kind != "side" {
				t.Fatal("Ctrl-H did not open Help")
			}
			w.Handle(tc.dismiss)
			if w.Sidebar != "" || w.Focus != tc.focus || w.Maximized != tc.maximized {
				t.Fatalf("closing Help left sidebar %q, focus %+v, maximized %v", w.Sidebar, w.Focus, w.Maximized)
			}
		})
	}
}

func TestHelpSidebarFitsAndWraps(t *testing.T) {
	w := fixture(t)
	w.Definition.Help = "Use Ctrl-X to maximize the focused pane.\nHelp also wraps for narrow terminals."
	w.Width = 174
	w.Height = 60
	w.Sidebar = "help"
	w.SetFocus(climit.Focus{Kind: "side"})
	w.Geometry(w.Bindings.SideRows)
	for _, line := range w.Bindings.SideRows() {
		if climit.DisplayWidth(line) > w.SideRect.W-2 {
			t.Fatalf("help text clipped: %q", line)
		}
	}
	view := climit.PlainText(w.Screen().Content)
	if !strings.Contains(view, "Ctrl-X to maximize") {
		t.Fatal("wide help is clipped")
	}
	w.Width = 60
	view = climit.PlainText(w.Screen().Content)
	if !strings.Contains(view, "terminals.") {
		t.Fatal("narrow help should wrap instead of truncate")
	}
	if w.InputRect.W == 0 {
		t.Fatal("help replaced the workspace")
	}
}

func TestOutputExternalEditDiscardsChanges(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(strconv.FormatBool(failed), func(t *testing.T) {
			w := fixture(t)
			w.Settings.Count = 2
			w.SyncSession()
			output := "first\n" + strings.Repeat("output line\n", 100) + "last\n"
			w.Bindings.Result(climit.Result{Slot: 1, Text: output})
			w.Panes[1].View.SetContent(output)
			w.Panes[1].View.GotoBottom()
			w.SetFocus(climit.Focus{Kind: "output", Slot: 1})
			input := w.Input.Value()
			generation := w.Panes[1].Generation
			visible := w.Panes[1].View.View()
			cmd := w.Handle(event.Key{Code: 'v', Mod: event.ModCtrl})
			if cmd == nil {
				t.Fatal("output editor did not launch")
			}
			path := w.EditorPath
			t.Cleanup(func() { os.Remove(path) })
			data, err := os.ReadFile(path)
			if err != nil || string(data) != output {
				t.Fatal("editor must receive full raw output")
			}
			before, err := os.ReadFile(w.SessionPath)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, []byte("user changed the output"), 0o600); err != nil {
				t.Fatal(err)
			}
			result := climit.EditorResult{DiscardPath: path}
			if failed {
				result.Err = os.ErrPermission
			}
			w.Handle(result)
			if !w.Screen().Mouse {
				t.Fatal("mouse not restored")
			}
			if _, err = os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("temporary output file retained")
			}
			after, err := os.ReadFile(w.SessionPath)
			if err != nil || string(after) != string(before) {
				t.Fatal("output edit changed saved session")
			}
			if w.Bindings.OutputText(1) != output || w.Input.Value() != input || w.Panes[1].Generation != generation || w.Panes[1].View.View() != visible {
				t.Fatal("output edit changed processing or displayed content")
			}
		})
	}
}

func TestDropdownAnchors(t *testing.T) {
	w := fixture(t)
	w.Width, w.Height = 180, 60
	w.OpenSide("global")
	w.Geometry(w.Bindings.SideRows)
	panel := w.GlobalPanel()
	w.GlobalRow = panel.FieldID("input-icons", 0)
	w.ActivateSide()
	if r, want := w.Bindings.MenuView().Rect, w.SideRect.Y+3+panel.Position(w.GlobalRow); r.Y != want {
		t.Fatalf("input icons dropdown at row %d, want %d", r.Y, want)
	}
	w.Menu = ""
	w.OpenSide("output")
	w.Geometry(w.Bindings.SideRows)
	for _, index := range []int{w.OutputPanel(false).FieldID("method", 0)} {
		w.Panes[w.Active].SelectedControl = index
		w.Scroll = 2
		w.ActivateSide()
		r := w.Bindings.MenuView().Rect
		want := w.SideRect.Y + 3 + w.OutputPanel(false).Position(index) - w.Scroll
		if r.Y != want {
			t.Fatalf("output control %d: got %d want %d", index, r.Y, want)
		}
		w.Menu = ""
	}
	w.Menu = "format"
	r := w.Bindings.MenuView().Rect
	pane := w.Panes[w.Active].Rect
	if r.X != pane.X+1+climit.DisplayWidth("OUTPUT-1 [≡] ") || r.Y != pane.Y+2 {
		t.Fatal("format anchor", r)
	}
	w.Menu = "plugin"
	w.SelectedSetting = climit.SettingsControl{Choices: []string{"one", "two"}}
	w.Panes[w.Active].SelectedControl = w.OutputPanel(false).FieldID("plugins", 0)
	anchor := w.SideRect.Y + 2 + w.OutputPanel(false).Position(w.OutputPanel(false).FieldID("plugins", 0)) - w.Scroll
	w.Height = anchor + 4
	r = w.Bindings.MenuView().Rect
	if r.Y+r.H != anchor {
		t.Fatal("menu should open above button", r, anchor)
	}
}

func TestLayoverOptionsToggleAndPersistence(t *testing.T) {
	w := fixture(t)
	w.Width, w.Height = 160, 50
	w.Geometry(w.Bindings.SideRows)
	input := w.InputRect
	w.OpenSide("global")
	if w.InputRect != input || w.SideRect.X == 0 {
		t.Fatal("default overlay rearranged the workspace")
	}
	w.GlobalRow = w.GlobalPanel().FieldID("layover", 0)
	w.ActivateSide()
	if w.Settings.Layover || w.InputRect.X == 0 || w.SideRect.X != 0 {
		t.Fatal("disabling layover did not restore side panes")
	}
	data, err := w.Bindings.EncodeSession()
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Bindings.LoadSession(data); err != nil || w.Settings.Layover {
		t.Fatal("layover setting did not round trip", err)
	}
	w.ActivateSide()
	if !w.Settings.Layover || w.InputRect != input {
		t.Fatal("enabling layover did not restore overlay")
	}
}
