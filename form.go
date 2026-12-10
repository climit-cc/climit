// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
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

var controlAt = ys.Function("climit.forms", "control-at")
var rowEnds = ys.Function("climit.forms", "row-ends")
var nextFormFocus = ys.Function("climit.forms", "next-focus")

func controlMetrics(controls []Control) *lang.Vector {
	entries := make([]any, len(controls))
	for i, c := range controls {
		entries[i] = lang.NewVector(ansi.StringWidth(c.Label), c.Padding, c.Activate != nil)
	}
	return lang.NewVector(entries...)
}

func (row FormRow) ControlAt(column int) int {
	return ys.Int(controlAt(controlMetrics(row.Controls), row.Indent, column))
}
func PackControls(controls []Control, width, indent int) []FormRow {
	ends := rowEnds(controlMetrics(controls), width-indent)
	var rows []FormRow
	start := 0
	for i := range lang.Count(ends) {
		end := ys.Int(ys.Item(ends, i))
		rows = append(rows, FormRow{Controls: controls[start:end], Indent: indent})
		start = end
	}
	return rows
}

func focusCells(rows []FormRow) *lang.Vector {
	cells := make([]any, len(rows))
	for i, row := range rows {
		if row.Input != nil {
			cells[i] = lang.NewVector(true)
			continue
		}
		enabled := make([]any, len(row.Controls))
		for j, c := range row.Controls {
			enabled[j] = c.Activate != nil
		}
		cells[i] = lang.NewVector(enabled...)
	}
	return lang.NewVector(cells...)
}

var formBody = ys.Function("climit.view", "form-body")
var disabledLabel = lang.NewFnFunc1(func(label any) any {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(label.(string))
})

func FormView(rows []FormRow, width, focusedRow, focusedColumn int) string {
	data := make([]any, len(rows))
	for i, row := range rows {
		controls := make([]any, len(row.Controls))
		for j, c := range row.Controls {
			controls[j] = lang.NewVector(c.Label, c.Padding, c.Activate != nil)
		}
		data[i] = lang.NewVector(row.Text, row.Indent, lang.NewVector(controls...))
	}
	body := formBody(lang.NewVector(data...), width, focusedRow, focusedColumn, renderButton, disabledLabel, clipColumns)
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("45")).Width(width).Render(body.(string))
}
