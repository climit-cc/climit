// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "time"

const hoverTipDelay = time.Second

type hoverTip struct {
	target     Focus
	text       string
	generation uint64
	ready      bool
}

type hoverTipTick uint64

var buttonTips = map[string]string{
	"title":       "About this application",
	"config":      "Open workspace options",
	"help":        "Show keyboard shortcuts and help",
	"web":         "Open this session in the browser",
	"share":       "Copy a link to this session",
	"insert-tab":  "Insert a tab at the input cursor",
	"undo":        "Undo. Hold to repeat",
	"redo":        "Redo. Hold to repeat",
	"clear":       "Clear input",
	"output":      "Select an output pane",
	"format":      "Select an output format",
	"pane-config": "Open options for this output pane",
	"<":           "Move output pane left",
	">":           "Move output pane right",
	"+":           "Duplicate output pane",
	"X":           "Close output pane",
	"close-side":  "Close this panel",
	"quit":        "Save and quit",
}

func (w *Workspace) setHover(target Focus, enabled bool, text string) Command {
	w.hover = Focus{}
	if enabled {
		w.hover = target
	} else if text != "" {
		text += " (inactive)"
	}
	if w.hoverTip.target == target && w.hoverTip.text == text {
		return nil
	}
	w.hoverTip = hoverTip{target: target, text: text, generation: w.hoverTip.generation + 1}
	if text == "" {
		return nil
	}
	tick := hoverTipTick(w.hoverTip.generation)
	return After(hoverTipDelay, func(time.Time) any { return tick })
}
