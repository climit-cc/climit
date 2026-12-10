// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

type Rect struct{ X, Y, W, H int }

type LayoutOptions struct {
	Width, Height, Count, Active, HelpWidth     int
	Mode, Sidebar, Phone, Focus, WorkspaceFocus string
	Layover, Maximized                          bool
	Split                                       float64
}

type Layout struct {
	Input, Side Rect
	Outputs     []Rect
	Single      bool
}

var gridLayout = ys.Function("climit.layout", "grid-columns")
var chooseLayout = ys.Function("climit.layout", "choose-grid-columns")
var arrangeLayout = ys.Function("climit.layout", "arrange")

// GridColumns chooses a grid for the available output area.
func GridColumns(width, height, count int) int {
	return ys.Int(gridLayout(width, height, count))
}

// ChooseGridColumns also accounts for full-height columns beside the grid.
func ChooseGridColumns(width, height, count, reserved int) int {
	return ys.Int(chooseLayout(width, height, count, reserved))
}

func layoutRect(v any) Rect {
	return Rect{
		X: ys.Int(ys.Item(v, 0)), Y: ys.Int(ys.Item(v, 1)),
		W: ys.Int(ys.Item(v, 2)), H: ys.Int(ys.Item(v, 3)),
	}
}

func Arrange(o LayoutOptions) Layout {
	state := lang.NewVector(o.Focus, o.WorkspaceFocus, o.Layover, o.Maximized)
	v := arrangeLayout(o.Width, o.Height, o.Count, o.Active,
		o.HelpWidth, o.Mode, o.Sidebar, o.Phone, state, o.Split)
	outs := ys.Item(v, 2)
	l := Layout{
		Input: layoutRect(ys.Item(v, 0)), Side: layoutRect(ys.Item(v, 1)),
		Outputs: make([]Rect, lang.Count(outs)), Single: ys.Item(v, 3).(bool),
	}
	for i := range l.Outputs {
		l.Outputs[i] = layoutRect(ys.Item(outs, i))
	}
	return l
}
