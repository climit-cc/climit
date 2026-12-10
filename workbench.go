// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/textarea"
)

// WorkspaceSettings holds the part of a session shared by all applications.
type WorkspaceSettings struct {
	Layover bool    `yaml:"layover-options"`
	Mouse   bool    `yaml:"mouse"`
	Live    bool    `yaml:"live"`
	Layout  string  `yaml:"layout"`
	Count   int     `yaml:"output-count"`
	Split   float64 `yaml:"split,omitempty"`
}

func (d Definition) Defaults() WorkspaceSettings {
	return WorkspaceSettings{Layover: d.Layover, Mouse: d.Mouse, Live: d.Live, Layout: d.Layout, Count: len(d.Outputs)}
}

// Pane owns raw output, display wrapping and cancellation of obsolete runs.
type Pane struct {
	maxWidth           int
	SelectedControl    int
	View               OutputView
	Raw                string
	Rect               Rect
	Generation         int
	Status             string
	cancel             context.CancelFunc
	pending, displayed *paneRun
}

func (p *Pane) Stop() {
	p.pending = nil
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.Generation++
}

func (p *Pane) SetContent(text string) {
	p.displayed = nil
	p.Raw = text
	p.wrap()
}

func (p *Pane) contentWidth() int {
	width := max(1, p.View.Width())
	if p.maxWidth > 0 {
		return min(width, p.maxWidth)
	}
	return width
}

func (p *Pane) wrap() {
	display := strings.ReplaceAll(p.Raw, "\t", "⟶ ")
	p.View.SetContent(WrapOutput(display, p.contentWidth()))
}

func (p *Pane) resize() {
	width := max(1, p.Rect.W-3)
	changed := p.View.Width() != width
	p.View.SetWidth(width)
	p.View.SetHeight(max(1, p.Rect.H-3))
	if changed && p.Raw != "" {
		p.wrap()
	}
}

type Result struct {
	Slot, Generation int
	Text             string
}

func (p *Pane) Run(slot int, process func(context.Context) string) Command {
	p.Stop()
	generation := p.Generation
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.Status = "Running"
	return func() any {
		defer cancel()
		return Result{slot, generation, process(ctx)}
	}
}

// ApplyResult ignores obsolete work and updates the matching pane atomically.
func (w *Workspace) ApplyResult(result Result) bool {
	if result.Slot < 0 || result.Slot >= w.Settings.Count {
		return false
	}
	pane := &w.Panes[result.Slot]
	if pane.Generation != result.Generation {
		return false
	}
	pane.SetContent(result.Text)
	pane.displayed, pane.pending = pane.pending, nil
	if pane.Status == "Stale" {
		return true
	}
	pane.Status = "Ready"
	for i := range w.Settings.Count {
		if w.Panes[i].Status != "Ready" {
			return true
		}
	}
	w.Status = "Ready"
	return true
}

// Workspace owns focus, layout, editing and menu navigation on both platforms.
type Workspace struct {
	runner                   Runner
	RepositoryURL            string
	ConfigEdit               ConfigFileEditor
	ShareBaseURL             string
	Field                    *FieldInput
	applyField               func(string) Command
	SessionPath, EditorPath  string
	ResumeRuns               []bool
	Host                     *BrowserHost
	Revision                 int
	Editing                  bool
	Transfer                 *TransferDialog
	Invalid                  string
	Discard                  bool
	InputArea                func(int, int, int, int, bool)
	RepositoryLink           func(bool)
	Modal, ModalTitle        string
	copyGeneration           int
	Bindings                 Bindings
	Definition               *Definition
	Settings                 *WorkspaceSettings
	Input                    *textarea.Model
	Panes                    []Pane
	Active                   int
	Focus                    Focus
	Sidebar, WorkspaceFocus  string
	Width, Height            int
	InputRect, SideRect      Rect
	Single, Maximized        bool
	GlobalRow, Scroll        int
	ManualScroll             bool
	Menu                     string
	Choice                   int
	Notice                   Notice
	QuitPending, PanePending bool
	Status                   string
	Browser                  bool
	Orientation              func() string
}

// NewWorkspace constructs the pane UI from a decoded application definition.
// Settings and input may be shared with the application's session adapter.
func NewWorkspace(d *Definition, settings *WorkspaceSettings, input *textarea.Model) *Workspace {
	w := &Workspace{Definition: d, Settings: settings, Input: input, Focus: Focus{Kind: "input"}, Status: "Ready", Panes: make([]Pane, d.MaxOutputs)}
	w.RepositoryURL = d.Site.RepositoryURL
	w.ResumeRuns = make([]bool, d.MaxOutputs)
	styles := input.Styles()
	styles.Focused.CursorLine = styles.Focused.CursorLine.UnsetBackground()
	styles.Blurred.CursorLine = styles.Blurred.CursorLine.UnsetBackground()
	input.SetStyles(styles)
	input.Prompt = ""
	for i := range w.Panes {
		w.Panes[i].maxWidth = d.MaxOutputWidth
		w.Panes[i].View = NewOutputView(1, 1)
	}
	return w
}

func (w *Workspace) PhoneOrientation() string {
	if !w.Browser {
		return ""
	}
	if w.Orientation != nil {
		return w.Orientation()
	}
	if w.Width <= 60 && w.Height*2 > w.Width {
		return "portrait"
	}
	return ""
}
func (w *Workspace) SideOverlay() bool { return w.Settings.Layover || w.PhoneOrientation() != "" }

func (w *Workspace) Geometry(helpRows func() []string) {
	phone := w.PhoneOrientation()
	helpWidth := 0
	if helpRows != nil && w.Sidebar == "help" && !w.Settings.Layover && phone == "" && !w.Maximized {
		for _, line := range helpRows() {
			helpWidth = max(helpWidth, DisplayWidth(line)+3)
		}
	}
	split := w.Settings.Split
	if split == 0 {
		split = w.Definition.Split.Default
	}
	layout := Arrange(LayoutOptions{
		Width: w.Width, Height: w.Height, Count: w.Settings.Count, Active: w.Active, HelpWidth: helpWidth,
		Mode: w.Settings.Layout, Sidebar: w.Sidebar, Phone: phone, Focus: w.Focus.Kind, WorkspaceFocus: w.WorkspaceFocus,
		Layover: w.Settings.Layover, Maximized: w.Maximized, Split: split,
	})
	w.InputRect, w.SideRect, w.Single = layout.Input, layout.Side, layout.Single
	w.Input.SetWidth(max(1, w.InputRect.W-3))
	w.Input.SetHeight(max(1, w.InputRect.H-3))
	for i := range w.Panes {
		r := Rect{}
		if i < len(layout.Outputs) {
			r = layout.Outputs[i]
		}
		w.Panes[i].Rect = r
		w.Panes[i].resize()
	}
}

func (w *Workspace) SetFocus(f Focus) {
	w.Focus = f
	w.Input.Blur()
	switch f.Kind {
	case "input":
		w.WorkspaceFocus = "input"
		w.Input.Focus()
	case "output", "format", "pane-config", "<", ">", "+", "X":
		w.WorkspaceFocus = "output"
		w.Active = f.Slot
	}
}

func (w *Workspace) Targets() []Focus {
	return w.Definition.FocusOrder(w.Settings.Count, w.Active, w.Browser, w.PhoneOrientation() != "", w.Sidebar != "", w.SideOverlay())
}

func (w *Workspace) Navigate(back bool) {
	targets := w.Targets()
	index := max(0, slices.Index(targets, w.Focus))
	delta := 1
	if back {
		delta = -1
	}
	w.SetFocus(targets[(index+delta+len(targets))%len(targets)])
}

func (w *Workspace) OpenSide(kind string) {
	defer w.arrange()
	if w.Sidebar == kind && kind != "output" {
		w.Sidebar = ""
		w.SetFocus(Focus{"output", w.Active})
	} else {
		w.Sidebar = kind
		w.SetFocus(Focus{Kind: "side"})
	}
	w.Scroll = 0
	w.ManualScroll = false
}

func (w *Workspace) FocusDigit(key string) bool {
	if !w.PanePending {
		return false
	}
	w.PanePending = false
	if len(key) != 1 || key[0] < '0' || key[0] > '9' {
		return key == "esc"
	}
	pane := int(key[0] - '0')
	if pane > w.Definition.MaxOutputs {
		return false
	}
	if pane == 0 {
		w.SetFocus(Focus{Kind: "input"})
	} else if pane <= w.Settings.Count {
		w.SetFocus(Focus{"output", pane - 1})
	}
	return true
}

// ReadPane handles editing and scrolling left over after shortcuts and dialogs.
func (w *Workspace) ReadPane(msg any, changed func() Command) Command {
	switch w.Focus.Kind {
	case "input":
		before := w.Input.Value()
		cmd := w.Input.Handle(msg)
		if w.Input.Value() != before {
			return Batch(cmd, changed())
		}
		return cmd
	case "output":
		return w.Panes[w.Active].View.Handle(msg)
	}
	return nil
}

func (w *Workspace) Page(direction int) {
	switch w.Focus.Kind {
	case "input":
		w.Input.Scroll(direction * max(1, w.InputRect.H-4))
	case "side":
		w.Scroll += direction * max(1, w.SideRect.H-4)
		w.ManualScroll = true
	case "output", "format", "pane-config", "<", ">", "+", "X":
		v := &w.Panes[w.Active].View
		v.SetYOffset(v.YOffset() + direction*max(1, v.Height()-1))
	}
}

func (w *Workspace) Wheel(v event.Pointer) bool {
	delta := 3
	if v.Button == event.WheelUp {
		delta = -3
	} else if v.Button != event.WheelDown {
		return false
	}
	switch {
	case w.SideRect.Contains(v.X, v.Y):
		w.Scroll += delta
		w.ManualScroll = true
	case w.InputRect.Contains(v.X, v.Y):
		w.Input.Scroll(delta)
	default:
		for i := range w.Settings.Count {
			p := &w.Panes[i]
			if p.Rect.Contains(v.X, v.Y) {
				p.View.Handle(v)
				break
			}
		}
	}
	return true
}
func (r Rect) Contains(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

func (w *Workspace) View(format func(int) string) WorkspaceView {
	v := WorkspaceView{
		Definition: w.Definition, Width: w.Width, Height: w.Height, Active: w.Active, Focus: w.Focus, Phone: w.PhoneOrientation() != "", Browser: w.Browser,
		Maximized: w.Maximized, Status: w.Status, Notice: w.Notice, PriorityStatus: w.PanePending || w.QuitPending,
		Hint: "Tab key to navigate.",
	}
	if shortcut := w.Definition.Shortcuts["help"]; shortcut != "" {
		label := strings.ToUpper(strings.TrimPrefix(shortcut, "ctrl+"))
		if strings.HasPrefix(shortcut, "ctrl+") {
			label = "Ctrl-" + label
		}
		v.Hint += " " + label + " for Help."
	}
	if w.Settings.Mouse {
		v.Hint = "Use Mouse or " + v.Hint
	}
	if w.PanePending {
		v.Status = fmt.Sprintf("Focus pane: 0 INPUT, 1-%d OUTPUT; Esc cancels", min(9, w.Definition.MaxOutputs))
	}
	if w.QuitPending {
		v.Status = "Press Ctrl-C again to save and quit"
	}
	offset, lines := w.Input.ScrollPosition()
	v.Input = PaneView{Rect: w.InputRect, Body: w.Input.View(), Offset: offset, Lines: lines}
	for i := range w.Settings.Count {
		p := &w.Panes[i]
		v.Outputs = append(v.Outputs, PaneView{Rect: p.Rect, Body: p.View.View(), Format: format(i), Offset: p.View.YOffset(), Lines: p.View.TotalLineCount()})
	}
	return v
}

// MenuRect anchors a menu to its pane button or settings row.
func (w *Workspace) MenuRect(row, count int) Rect {
	width := min(40, w.Width)
	height := min(count+2, max(1, w.Height-3))
	x := w.SideRect.X + 3
	anchorY := w.SideRect.Y + 2 + row - w.Scroll
	if w.Menu == "format" || w.Menu == "output-select" {
		r := w.Panes[w.Active].Rect
		x, anchorY = r.X+10, r.Y+1
		if w.PhoneOrientation() != "" {
			x += 4
		}
		if w.Menu == "output-select" {
			x = r.X + 1
		}
	}
	y := anchorY + 1
	// Prefer below the button, then above it if the menu will not fit.
	if y+height > w.Height-2 && anchorY-height >= 0 {
		y = anchorY - height
	}
	return Rect{X: max(0, min(x, w.Width-width)), Y: max(0, min(y, w.Height-height-2)), W: width, H: height}
}

// SyncFocus reconciles focus and layout with the current output count.
func (w *Workspace) SyncFocus() {
	if w.Active >= w.Settings.Count {
		w.Active = w.Settings.Count - 1
		if w.Sidebar == "output" {
			w.Sidebar = ""
			w.SetFocus(Focus{Kind: "output", Slot: w.Active})
		} else if w.Focus.Kind == "output" || w.Focus.Kind == "format" || w.Focus.Kind == "pane-config" {
			w.SetFocus(Focus{Kind: "output", Slot: w.Active})
		}
	}
	w.arrange()
}
