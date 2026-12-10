// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

// Canvas composes terminal content using display columns, including ANSI styles.
type Canvas struct {
	width int
	rows  []string
}

func NewCanvas(width, height int) *Canvas {
	c := &Canvas{width: width, rows: make([]string, max(1, height))}
	for i := range c.rows {
		c.rows[i] = strings.Repeat(" ", max(1, width))
	}
	return c
}

func (c *Canvas) Put(x, y int, text string) {
	if x < 0 || y < 0 || y >= len(c.rows) || x >= c.width {
		return
	}
	text = ansi.Truncate(text, c.width-x, "")
	end := x + ansi.StringWidth(text)
	line := c.rows[y]
	c.rows[y] = ansi.Truncate(line, x, "") + text + ansi.TruncateLeft(line, end, "")
}

func (c *Canvas) String() string { return strings.Join(c.rows, "\n") }

var drawFrame = ys.Function("climit.view", "frame")
var clipColumns = lang.NewFnFunc2(func(text, width any) any {
	return Clip(text.(string), ys.Int(width), "")
})

func (c *Canvas) putCell() lang.IFn {
	return lang.NewFnFunc3(func(x, y, text any) any {
		c.Put(ys.Int(x), ys.Int(y), text.(string))
		return nil
	})
}

func (c *Canvas) Frame(r Rect, title, body string, focused, maximized bool) {
	box := lang.NewFnFunc3(func(content, color, thick any) any {
		border := lipgloss.RoundedBorder()
		if thick.(bool) {
			border = lipgloss.ThickBorder()
		}
		return lipgloss.NewStyle().Border(border).BorderForeground(lipgloss.Color(color.(string))).
			Width(r.W).Height(r.H).Render(content.(string))
	})
	drawFrame(rectVector(r), Muted(title), body, focused, maximized, clipColumns, box, c.putCell())
}

func Button(label string, focused bool) string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	if focused {
		style = style.Background(lipgloss.Color("24")).Foreground(lipgloss.Color("230"))
	}
	return style.Render(label)
}

var drawScrollbar = ys.Function("climit.view", "scrollbar")

func Scrollbar(body string, width, height, offset, total int) string {
	track := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("│")
	thumb := lipgloss.NewStyle().Foreground(lipgloss.Color("45")).Render("┃")
	return drawScrollbar(body, width, height, offset, total, track, thumb, fitColumns).(string)
}
