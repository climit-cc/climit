// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// HeaderAction identifies an action also available to keyboard navigation.
type HeaderAction struct {
	Action       string
	Label        string
	TerminalOnly bool `yaml:"terminal-only"`
}

type Focus struct {
	Kind string
	Slot int
}

// The trigram ☰ has conflicting cell widths across Unicode versions.
const menuGlyph = "≡"

func (d Definition) HeaderActions(browser bool) []HeaderAction {
	actions := make([]HeaderAction, 0, len(d.Header)+1)
	hasMenu := false
	for _, action := range d.Header {
		if action.Action == "config" {
			if !hasMenu {
				actions = append(actions, HeaderAction{Action: "main-menu", Label: menuGlyph})
				hasMenu = true
			}
			continue
		}
		if action.Action == "help" || browser && action.TerminalOnly {
			continue
		}
		if action.Action == "web" && (action.Label == "Web" || action.Label == "Browser") {
			action.Label = "↗"
		}
		if action.Action == "share" && action.Label == "Share" {
			action.Label = "↑"
		}
		actions = append(actions, action)
	}
	if !hasMenu {
		actions = append([]HeaderAction{{Action: "main-menu", Label: menuGlyph}}, actions...)
	}
	return actions
}

// header places each button once for both drawing and mouse hit testing.
func (d Definition) header(browser bool, visit func(x int, label, action string)) int {
	x := ansi.StringWidth(d.Title) + 2
	for _, item := range d.HeaderActions(browser) {
		label := "[" + item.Label + "]"
		visit(x, label, item.Action)
		x += ansi.StringWidth(label) + 2
	}
	return x
}

func (d Definition) HeaderHit(browser bool, column int) string {
	hit := ""
	d.header(browser, func(x int, label, action string) {
		if column >= x && column < x+ansi.StringWidth(label) {
			hit = action
		}
	})
	return hit
}

func (d *Definition) hasOutputOptions() bool {
	return len(d.Panels["output"]) > 0
}

const paneControls = "<>+X"

func (d Definition) paneControlEnabled(key byte, count int) bool {
	if key == '+' {
		return count < d.MaxOutputs
	}
	return count > 1
}

// controlStart is relative to the first cell inside the left border.
func controlStart(width int) int {
	return width - 3 - (2*len(paneControls) - 1)
}

// sideCloseColumn is relative to the first cell inside the sidebar border.
func sideCloseColumn(width int) int { return max(0, width-9) }

const inputTitle = "INPUT"

type inputControls struct {
	unicode, undo, redo bool
}

func (w *Workspace) inputControls() inputControls {
	return inputControls{
		unicode: w.inputIcons == unicodeInputIcons ||
			w.inputIcons == autoInputIcons && !w.Browser && w.inputGlyphsAvailable,
		undo: w.Input.CanUndo(),
		redo: w.Input.CanRedo(),
	}
}

// each places complete buttons against the right edge of the input pane.
func (c inputControls) each(width int, visit func(x int, label, action string, enabled bool)) {
	labels := [...]string{"[⟶]", "[<]", "[>]", "[X]"}
	if c.unicode {
		for i, glyph := range inputGlyphs {
			labels[i+1] = "[" + string(glyph) + "]"
		}
	}
	actions := [...]string{"insert-tab", "undo", "redo", "clear"}
	enabled := [...]bool{true, c.undo, c.redo, true}
	x := width - 3 - ansi.StringWidth(strings.Join(labels[:], " "))
	for i, label := range labels {
		if x > len(inputTitle) {
			visit(x, label, actions[i], enabled[i])
		}
		x += ansi.StringWidth(label) + 1
	}
}

// outputHeading places the visible labels for drawing and pointer hit testing.
func (d Definition) outputHeading(slot, count, width int, format string, phone bool,
	visit func(x int, label, action string, enabled bool),
) {
	start := controlStart(width)
	controls := !phone && start >= 0
	limit := width - 2
	if controls {
		limit = start - 1
	}
	x := 0
	add := func(label, action string) {
		if x < limit {
			visit(x, ansi.Truncate(label, limit-x, ""), action, action != "")
		}
		x += ansi.StringWidth(label) + 1
	}
	name := fmt.Sprintf("OUTPUT-%d", slot+1)
	if phone {
		add("["+name+" ▾]", "output")
	} else {
		add(name, "")
	}
	if d.hasOutputOptions() {
		add("["+menuGlyph+"]", "pane-config")
	}
	add("["+format+" ▾]", "format")
	if controls {
		for i := range len(paneControls) {
			key := paneControls[i]
			visit(start+2*i, string(key), string(key), d.paneControlEnabled(key, count))
		}
	}
}

// FocusOrder lists keyboard targets in visual order. A modal sidebar captures focus.
func (d Definition) FocusOrder(count, active int, browser, phone, sidebar, modal bool) []Focus {
	var targets []Focus
	if sidebar {
		targets = append(targets, Focus{Kind: "side"})
	}
	if !sidebar || !modal {
		targets = append(targets, Focus{Kind: "input"})
		for i := range count {
			if phone && i != active {
				continue
			}
			targets = append(targets, Focus{"output", i})
			if d.hasOutputOptions() {
				targets = append(targets, Focus{"pane-config", i})
			}
			targets = append(targets, Focus{"format", i})
			for j := 0; !phone && j < len(paneControls); j++ {
				k := paneControls[j]
				if d.paneControlEnabled(k, count) {
					targets = append(targets, Focus{string(k), i})
				}
			}
		}
	}
	for _, action := range d.HeaderActions(browser) {
		targets = append(targets, Focus{Kind: action.Action})
	}
	if !browser {
		targets = append(targets, Focus{Kind: "quit"})
	}
	return targets
}

type PaneView struct {
	Rect          Rect
	Body          string
	Format        string
	Offset, Lines int
}

type SidebarView struct {
	Rect     Rect
	Kind     string
	Rows     []string
	Selected int
	Scroll   *int
	Manual   bool
}

type MenuView struct {
	Rect     Rect
	Choices  []string
	Selected int
	Disabled []bool
}

func (m MenuView) Hit(x, y int) (int, bool) {
	r := m.Rect
	if x < r.X || x >= r.X+r.W || y <= r.Y || y >= r.Y+r.H-1 {
		return 0, false
	}
	i := max(0, m.Selected-r.H+3) + y - r.Y - 1
	return i, i < len(m.Choices)
}

func (m MenuView) draw(c *Canvas) {
	r := m.Rect
	rows := []string{"Select:"}
	for i := max(0, m.Selected-r.H+3); i < len(m.Choices) && len(rows) < r.H-1; i++ {
		prefix := "  "
		if i == m.Selected {
			prefix = "› "
		}
		label := prefix + m.Choices[i]
		if i < len(m.Disabled) && m.Disabled[i] {
			label = Muted(label)
		}
		rows = append(rows, label)
	}
	rows = append(rows, "Enter: select  Esc: cancel")
	for i, line := range rows {
		c.Put(r.X, r.Y+i, MenuLine(line, r.W))
	}
}

type Overlay struct {
	Rect Rect
	Body string
}
type WorkspaceView struct {
	Definition                       *Definition
	Width, Height, Active            int
	Focus                            Focus
	Phone, Browser, Maximized, Mouse bool
	Input                            PaneView
	Outputs                          []PaneView
	Side                             SidebarView
	Menu                             *MenuView
	Overlay                          *Overlay
	Status, Hint                     string
	Notice                           Notice
	confirmNotice                    Notice
	inputControls                    inputControls
	PriorityStatus                   bool
	hover                            Focus
	hoverTip                         string
}

func (w WorkspaceView) Render() string {
	c := NewCanvas(w.Width, w.Height)
	c.Put(0, 0, Title(w.Definition.Title))
	noticeX := w.Definition.header(w.Browser, func(x int, label, action string) {
		c.Put(x, 0, button(label, w.Focus.Kind == action, w.hover == (Focus{Kind: action})))
	})
	headerWidth := w.Width
	if !w.Browser && headerWidth > 0 {
		headerWidth--
		c.Put(headerWidth, 0, button("X", w.Focus.Kind == "quit", w.hover.Kind == "quit"))
	}
	headerNotice := w.Notice.Text != "" && noticeX+ansi.StringWidth(w.Notice.Text) <= headerWidth
	if headerNotice {
		c.Put(noticeX, 0, w.Notice.View())
	} else if w.Notice.Text == "" && w.hoverTip != "" && noticeX < headerWidth {
		c.Put(noticeX, 0, Muted(Clip(w.hoverTip, headerWidth-noticeX, "…")))
	}
	pane := func(p PaneView, title string, focused bool) {
		c.Frame(p.Rect, title, Scrollbar(p.Body, p.Rect.W-2, p.Rect.H-3, p.Offset, p.Lines), focused, w.Maximized)
	}
	inputHeading := inputTitle
	w.inputControls.each(w.Input.Rect.W, func(x int, label, action string, enabled bool) {
		inputHeading += strings.Repeat(" ", x-ansi.StringWidth(inputHeading))
		if enabled || w.Focus.Kind == action {
			inputHeading += button(label, w.Focus.Kind == action, w.hover.Kind == action)
		} else {
			inputHeading += Muted(label)
		}
	})
	pane(w.Input, inputHeading, w.Focus.Kind == "input")
	for i, p := range w.Outputs {
		var title strings.Builder
		end := 0
		w.Definition.outputHeading(i, len(w.Outputs), p.Rect.W, p.Format, w.Phone,
			func(x int, label, action string, enabled bool) {
				title.WriteString(strings.Repeat(" ", x-end))
				end = x + ansi.StringWidth(label)
				if enabled {
					target := Focus{action, i}
					label = button(label, w.Focus == target, w.hover == target)
				} else if action != "" {
					label = Muted(label)
				}
				title.WriteString(label)
			})
		pane(p, title.String(), w.Active == i && w.Focus.Kind != "input" && w.Focus.Kind != "side")
	}
	if s := w.Side; s.Rect.W > 0 && s.Scroll != nil {
		rows := s.Rows
		h := max(1, s.Rect.H-3)
		scroll := *s.Scroll
		title := "OPTIONS"
		switch s.Kind {
		case "help":
			title = "SHORTCUTS"
			rows = strings.Split(Wrap(strings.Join(rows, "\n"), max(1, s.Rect.W-3)), "\n")
		case "output":
			title = fmt.Sprintf("OPTIONS OUTPUT-%d", w.Active+1)
		}
		if s.Kind != "help" && !s.Manual {
			scroll = max(s.Selected-h+1, min(s.Selected, scroll))
		}
		scroll = max(0, min(scroll, len(rows)-h))
		*s.Scroll = scroll
		title = ansi.Truncate(title, max(0, s.Rect.W-10), "")
		title += strings.Repeat(" ", sideCloseColumn(s.Rect.W)-ansi.StringWidth(title)) +
			button("[Close]", false, w.hover.Kind == "close-side")
		pane(PaneView{Rect: s.Rect, Body: strings.Join(rows[scroll:min(len(rows), scroll+h)], "\n"), Offset: scroll, Lines: len(rows)}, title, w.Focus.Kind == "side")
	}
	status := StatusText(w.Status)
	if w.Notice.Text != "" && !headerNotice && !w.PriorityStatus {
		status = w.Notice.View()
	}
	if w.confirmNotice.Text != "" {
		status = w.confirmNotice.View()
	}
	c.Put(0, w.Height-1, status)
	if x := w.Width - DisplayWidth(w.Hint); !w.Phone && x > DisplayWidth(status) {
		c.Put(x, w.Height-1, Muted(w.Hint))
	}
	if w.Menu != nil {
		w.Menu.draw(c)
	}
	if w.Overlay != nil {
		for i, line := range strings.Split(w.Overlay.Body, "\n") {
			c.Put(w.Overlay.Rect.X, w.Overlay.Rect.Y+i, line)
		}
	}
	return c.String()
}

func Title(text string) string {
	return styledTitle(text, false)
}

func styledTitle(text string, hovered bool) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45")).
		Underline(hovered).Render(text)
}

func StatusText(text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("226")).Render(text)
}

func Muted(text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render(text)
}

const menuBackground = ansi.IndexedColor(235)

func MenuLine(text string, width int) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Background(menuBackground).Render(ansi.Truncate(text, width, ""))
}
func Wrap(text string, width int) string              { return ansi.Wrap(text, width, "") }
func DisplayWidth(text string) int                    { return ansi.StringWidth(text) }
func PlainText(text string) string                    { return ansi.Strip(text) }
func DisplayHeight(text string) int                   { return lipgloss.Height(text) }
func Clip(text string, width int, tail string) string { return ansi.Truncate(text, width, tail) }
func WrapOutput(text string, width int) string        { return ansi.Hardwrap(text, width, true) }

func Dialog(width, height int, title, text string) string {
	box := lipgloss.NewStyle().Width(min(max(width-8, 10), 90)).Border(lipgloss.RoundedBorder()).Padding(1, 2).Render(Title(title) + "\n\n" + text + "\n\n" + Button("[Close]", false))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func ControlLabel(label string, active, focused bool) string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	if active {
		style = style.Bold(true).Foreground(lipgloss.Color("114"))
	}
	if focused {
		style = style.Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("24"))
	}
	return style.Render(label)
}

func BorderedPanel(r Rect, focused bool, title, body string) string {
	color := "240"
	if focused {
		color = "45"
	}
	return lipgloss.NewStyle().Width(r.W).Height(r.H).MaxWidth(r.W).MaxHeight(r.H).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(color)).Render(title + "\n" + body)
}
func Rows(panes ...string) string    { return lipgloss.JoinVertical(lipgloss.Left, panes...) }
func Columns(panes ...string) string { return lipgloss.JoinHorizontal(lipgloss.Top, panes...) }
func OverlayMenu(background string, rows []string, r Rect) string {
	lines := strings.Split(background, "\n")
	for len(lines) < r.Y+len(rows) {
		lines = append(lines, "")
	}
	for i, text := range rows {
		y := r.Y + i
		if y < 0 {
			continue
		}
		before := ansi.Truncate(lines[y], r.X, "")
		lines[y] = before + strings.Repeat(" ", max(0, r.X-ansi.StringWidth(before))) + MenuLine(text, r.W) + ansi.TruncateLeft(lines[y], r.X+r.W, "")
	}
	return strings.Join(lines, "\n")
}

func Warning(text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")).Render(text)
}

func Inset(text string) string { return lipgloss.NewStyle().Padding(1, 2).Render(text) }

func Paragraph(text string, width int) string { return lipgloss.NewStyle().Width(width).Render(text) }
