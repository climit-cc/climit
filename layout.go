// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "math"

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

type gridShape struct {
	width, height int
	count         int
	columns       int
	previous      map[int]int
}

func gridRows(count, columns int) int {
	return (count + columns - 1) / columns
}

func (g *gridShape) chooseColumns(width, height, count int) int {
	if g == nil {
		return ChooseGridColumns(width, height, count, 1)
	}
	if g.previous == nil || g.width != width || g.height != height {
		*g = gridShape{width: width, height: height, previous: make(map[int]int)}
	}
	columns := g.previous[count]
	// Fill an empty cell on addition. On removal, restore the grid last
	// used for the smaller count at these dimensions.
	if count > g.count && g.columns > 0 &&
		gridRows(count, g.columns) == gridRows(g.count, g.columns) {
		columns = g.columns
	}
	if columns == 0 {
		columns = ChooseGridColumns(width, height, count, 1)
	}
	g.previous[count] = columns
	g.count, g.columns = count, columns
	return columns
}

// GridColumns chooses readable cells with a terminal-cell aspect ratio of 2.5.
func GridColumns(width, height, count int) int {
	return ChooseGridColumns(width, height, count, 0)
}

// ChooseGridColumns accounts for reserved full-height columns beside the grid.
func ChooseGridColumns(width, height, count, reserved int) int {
	best, unused, score := 0, count, math.Inf(1)
	for cols := 1; cols <= count; cols++ {
		rows := gridRows(count, cols)
		cw, ch := width/(cols+reserved), height/rows
		if cw < 28 || ch < 6 {
			continue
		}
		distance := math.Abs(float64(cw)/float64(ch) - 2.5)
		holes := cols*rows - count
		if distance < score || distance == score && holes < unused {
			best, unused, score = cols, holes, distance
		}
	}
	return best
}

func Arrange(options LayoutOptions) Layout {
	return arrange(options, nil)
}

func arrange(options LayoutOptions, grid *gridShape) (result Layout) {
	result.Outputs = make([]Rect, max(options.Count, options.Active+1))
	r := Rect{0, 1, max(1, options.Width), max(1, options.Height-2)}
	result.Side = Rect{}
	if options.Layover && !(options.Phone != "") && options.Sidebar != "" {
		defer func() {
			width := min(76, options.Width)
			height := min(34, r.H)
			if options.Maximized && options.Focus == "side" {
				width, height = options.Width, r.H
			}
			result.Side = Rect{
				(options.Width - width) / 2,
				1 + (r.H-height)/2, width, height,
			}
		}()
	}
	result.Input = Rect{}
	for i := range result.Outputs {
		result.Outputs[i] = Rect{}
	}
	if (options.Phone != "") && (!options.Maximized || options.Sidebar != "") {
		result.Single = false
		if options.Sidebar != "" {
			result.Side = r
		} else {
			result.Input = Rect{r.X, r.Y, r.W, r.H / 2}
			result.Outputs[options.Active] = Rect{r.X, r.Y + r.H/2, r.W, r.H - r.H/2}
			if options.Phone == "landscape" {
				result.Input = Rect{r.X, r.Y, r.W / 2, r.H}
				result.Outputs[options.Active] = Rect{r.X + r.W/2, r.Y, r.W - r.W/2, r.H}
			}
		}
		return
	}
	if options.Maximized {
		result.Single = true
		if options.Focus == "output" || options.Focus == "format" || options.Focus == "pane-config" || options.WorkspaceFocus == "output" {
			result.Outputs[options.Active] = r
		} else {
			result.Input = r
		}
		return
	}
	layout := options.Mode
	result.Single = false
	if !options.Layover && options.Sidebar != "" {
		split := options.Split

		width := min(44, int(float64(r.W)*(1-split)))
		if options.Sidebar == "help" {
			desired := options.HelpWidth
			available := r.W - 28
			if r.W < 56 {
				available = r.W / 2
			}
			width = min(desired, max(1, available))
		}
		result.Side = Rect{r.X, r.Y, width, r.H}
		r.X += width
		r.W -= width
	}

	if !result.Single {
		switch layout {
		case "columns":
			count := options.Count + 1
			// Preserve explicit columns while each pane can fit its borders
			// and at least one content cell.
			if r.W/count < 3 || r.H < 4 {
				result.Single = true
				break
			}
			result.Input = Rect{r.X, r.Y, r.W / count, r.H}
			for i := 0; i < options.Count; i++ {
				left, right := (i+1)*r.W/count, (i+2)*r.W/count
				result.Outputs[i] = Rect{r.X + left, r.Y, right - left, r.H}
			}
		case "rows":
			h := r.H / (options.Count + 1)
			if h < 6 || r.W < 28 {
				result.Single = true
				break
			}
			result.Input = Rect{r.X, r.Y, r.W, h}
			for i := 0; i < options.Count; i++ {
				result.Outputs[i] = Rect{r.X, r.Y + (i+1)*h, r.W, h}
			}
		default:
			area := r
			cols := 0
			if layout == "grid" {
				cols = grid.chooseColumns(r.W, r.H, options.Count)
				if cols == 0 {
					result.Single = true
					break
				}
				inputWidth := r.W / (cols + 1)
				result.Input = Rect{r.X, r.Y, inputWidth, r.H}
				area.X += inputWidth
				area.W -= inputWidth
			} else {
				result.Input = Rect{r.X, r.Y, r.W, r.H / 2}
				area.Y += r.H / 2
				area.H -= r.H / 2
			}
			if layout != "grid" {
				cols = GridColumns(area.W, area.H, options.Count)
			}
			if cols == 0 || result.Input.W < 28 || result.Input.H < 6 {
				result.Single = true
				break
			}
			rows := gridRows(options.Count, cols)
			for i := 0; i < options.Count; i++ {
				x, y := i%cols, i/cols
				left, right := x*area.W/cols, (x+1)*area.W/cols
				top, bottom := y*area.H/rows, (y+1)*area.H/rows
				result.Outputs[i] = Rect{area.X + left, area.Y + top, right - left, bottom - top}
			}
		}
	}
	if result.Single {
		result.Input = Rect{}
		for i := range result.Outputs {
			result.Outputs[i] = Rect{}
		}
		if options.Focus == "input" || options.WorkspaceFocus != "output" && options.Focus != "output" && options.Focus != "format" && options.Focus != "pane-config" {
			result.Input = r
		} else {
			result.Outputs[options.Active] = r
		}
	}
	return result
}
