// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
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

func (d Definition) HeaderActions(browser bool) []HeaderAction {
	actions := make([]HeaderAction, 0, len(d.Header))
	for _, action := range d.Header {
		if browser && action.TerminalOnly {
			continue
		}
		actions = append(actions, action)
	}
	return actions
}

var placeHeader = ys.Function("climit.view", "header")
var hitHeader = ys.Function("climit.view", "header-hit")

func (d Definition) header(browser bool) any {
	var items []any
	for _, item := range d.HeaderActions(browser) {
		items = append(items, lang.NewVector(item.Label, item.Action))
	}
	return placeHeader(d.Title, lang.NewVector(items...), displayColumns)
}

func (d Definition) HeaderHit(browser bool, column int) string {
	header := d.header(browser)
	action, _ := hitHeader(DisplayWidth(d.Title), ys.Item(header, 1), column).(string)
	return action
}

func (d *Definition) hasOutputOptions() bool {
	return len(d.Panels["output"]) > 0
}

const paneControls = "<>+X"

var paneControlsStart = ys.Function("climit.view", "control-start")

// controlStart is relative to the first cell inside the left border.
func controlStart(width int) int {
	return ys.Int(paneControlsStart(width, paneControls))
}

// FocusOrder lists keyboard targets in visual order. A modal sidebar captures focus.
func (d Definition) FocusOrder(count, active int, browser, phone, sidebar, modal bool) []Focus {
	targets := paneFocusOrder(count, active, d.MaxOutputs, phone, sidebar, modal, d.hasOutputOptions())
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
}

var hitMenu = ys.Function("climit.view", "menu-hit")

func (m MenuView) Hit(x, y int) (int, bool) {
	hit := hitMenu(rectVector(m.Rect), m.Selected, len(m.Choices), x, y)
	if hit == nil {
		return 0, false
	}
	return ys.Int(ys.Item(hit, 0)), ys.Item(hit, 1).(bool)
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
	PriorityStatus                   bool
}

var renderWorkspace = ys.Function("climit.view", "render")

var fitColumns = lang.NewFnFunc3(func(text, limit, width any) any {
	label := Clip(text.(string), ys.Int(limit), "")
	return label + strings.Repeat(" ", max(0, ys.Int(width)-DisplayWidth(label)))
})

var renderButton = lang.NewFnFunc2(func(label, focused any) any {
	return Button(label.(string), focused.(bool))
})
var renderMenuLine = lang.NewFnFunc2(func(line, width any) any {
	return MenuLine(line.(string), ys.Int(width))
})

var viewTools = lang.NewVector(
	renderButton,
	lang.NewFnFunc1(func(text any) any { return Muted(text.(string)) }),
	displayColumns,
	fitColumns,
	previewWrap,
)

func (p PaneView) renderData() any {
	return lang.NewVector(rectVector(p.Rect), p.Body, p.Format, p.Offset, p.Lines)
}

func (w WorkspaceView) Render() string {
	c := NewCanvas(w.Width, w.Height)
	paint := lang.NewVector(
		c.putCell(),
		lang.NewFnFunc3(func(p, title, focused any) any {
			r := layoutRect(ys.Item(p, 0))
			body := Scrollbar(ys.Item(p, 1).(string), r.W-2, r.H-3, ys.Int(ys.Item(p, 3)), ys.Int(ys.Item(p, 4)))
			c.Frame(r, title.(string), body, focused.(bool), w.Maximized)
			return nil
		}),
		renderMenuLine,
	)
	var side, menu, overlay any
	if s := w.Side; s.Rect.W > 0 && s.Scroll != nil {
		side = lang.NewVector(rectVector(s.Rect), s.Kind, ys.Strings(s.Rows), s.Selected, *s.Scroll, s.Manual)
	}
	if m := w.Menu; m != nil {
		menu = lang.NewVector(rectVector(m.Rect), ys.Strings(m.Choices), m.Selected)
	}
	if o := w.Overlay; o != nil {
		overlay = lang.NewVector(rectVector(o.Rect), o.Body)
	}
	outputs := make([]any, len(w.Outputs))
	for i, p := range w.Outputs {
		outputs[i] = p.renderData()
	}
	screen := lang.NewVector(w.Width, w.Height, w.Active, lang.NewVector(w.Focus.Kind, w.Focus.Slot),
		w.Phone, w.Browser, w.Definition.hasOutputOptions(), paneControls,
		enabledPaneControls(len(outputs), w.Definition.MaxOutputs))
	chrome := lang.NewVector(Title(w.Definition.Title), w.Definition.header(w.Browser),
		w.Notice.View(), w.Notice.Text, StatusText(w.Status), w.PriorityStatus, w.Hint)
	scroll := renderWorkspace(screen, chrome, lang.NewVector(w.Input.renderData(), lang.NewVector(outputs...)),
		side, menu, overlay, viewTools, paint)
	if scroll != nil {
		*w.Side.Scroll = ys.Int(scroll)
	}
	return c.String()
}

func Title(text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45")).Render(text)
}

func StatusText(text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("226")).Render(text)
}

func Muted(text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render(text)
}

func MenuLine(text string, width int) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Background(lipgloss.Color("235")).Render(ansi.Truncate(text, width, ""))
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

var overlayMenu = ys.Function("climit.view", "overlay-menu")
var suffixColumns = lang.NewFnFunc2(func(text, start any) any {
	return ansi.TruncateLeft(text.(string), ys.Int(start), "")
})

func OverlayMenu(background string, rows []string, r Rect) string {
	return overlayMenu(background, ys.Strings(rows), rectVector(r), fitColumns, renderMenuLine, suffixColumns).(string)
}

func Warning(text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")).Render(text)
}

func Inset(text string) string { return lipgloss.NewStyle().Padding(1, 2).Render(text) }

func Paragraph(text string, width int) string { return lipgloss.NewStyle().Width(width).Render(text) }
