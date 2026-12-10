// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type Control struct {
	Label    string
	Padding  int
	Activate func() Command
}

type FormRow struct {
	Text     string
	Controls []Control
	Input    *FieldInput
	Indent   int
}

func (row FormRow) ControlAt(column int) int {
	x := row.Indent
	for i, control := range row.Controls {
		width := ansi.StringWidth(control.Label)
		if column >= x && column < x+width && control.Activate != nil {
			return i
		}
		x += width + control.Padding + 2
	}
	return -1
}

func PackControls(controls []Control, width, indent int) []FormRow {
	width -= indent
	var rows []FormRow
	start, used := 0, 0
	for i, control := range controls {
		size := ansi.StringWidth(control.Label)
		if i > start && used+2+size > width {
			rows = append(rows, FormRow{Controls: controls[start:i], Indent: indent})
			start, used = i, 0
		}
		if i > start {
			used += 2
		}
		used += size + control.Padding
	}
	if start < len(controls) {
		rows = append(rows, FormRow{Controls: controls[start:], Indent: indent})
	}
	return rows
}

func FormView(rows []FormRow, width, focusedRow, focusedColumn int) string {
	var lines []string
	for i, row := range rows {
		prefix := "  "
		if i == focusedRow {
			prefix = "› "
		}
		var controls []string
		for col, control := range row.Controls {
			focused := i == focusedRow && col == focusedColumn
			label := Button(control.Label, focused)
			if control.Activate == nil {
				label = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(control.Label)
			}
			if col+1 < len(row.Controls) {
				label += strings.Repeat(" ", control.Padding)
			}
			controls = append(controls, label)
		}
		line := prefix + row.Text + strings.Repeat(" ", row.Indent) + strings.Join(controls, "  ")
		lines = append(lines, ansi.Truncate(line, max(1, width-2), ""))
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("45")).Width(width).Render(strings.Join(lines, "\n"))
	return box
}
