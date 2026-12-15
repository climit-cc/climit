// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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

func (c *Canvas) Frame(r Rect, title, body string, focused, maximized bool) {
	if r.W < 2 || r.H < 3 {
		return
	}
	color := "240"
	if focused {
		color = "45"
	}
	border := lipgloss.RoundedBorder()
	if maximized {
		color = "214"
		border = lipgloss.ThickBorder()
	}
	style := lipgloss.NewStyle().Border(border).BorderForeground(lipgloss.Color(color)).Width(r.W).Height(r.H)
	lines := strings.Split(lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render(title)+"\n"+body, "\n")
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], r.W-2, "")
	}
	if len(lines) > r.H-2 {
		lines = lines[:r.H-2]
	}
	box := style.Render(strings.Join(lines, "\n"))
	for i, line := range strings.Split(box, "\n") {
		if i < r.H {
			c.Put(r.X, r.Y+i, line)
		}
	}
}

func Button(label string, focused bool) string {
	return button(label, focused, false)
}

func button(label string, focused, hovered bool) string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	if focused {
		style = style.Background(lipgloss.Color("24")).Foreground(lipgloss.Color("230"))
	}
	return style.Underline(hovered).Render(label)
}

func Scrollbar(body string, width, height, offset, total int) string {
	if width < 2 || height < 1 || total <= height {
		return body
	}
	thumb := max(1, height*height/total)
	offset = max(0, min(offset, total-height))
	start := offset * (height - thumb) / (total - height)
	lines := strings.Split(body, "\n")
	rows := make([]string, height)
	for i := range rows {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], width-1, "")
		}
		line += strings.Repeat(" ", max(0, width-1-ansi.StringWidth(line)))
		marker, color := "│", "240"
		if i >= start && i < start+thumb {
			marker, color = "┃", "45"
		}
		rows[i] = line + lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(marker)
	}
	return strings.Join(rows, "\n")
}
