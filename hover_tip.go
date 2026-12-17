// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"slices"
	"strings"
	"time"
)

const hoverTipDelay = time.Second

type hoverTip struct {
	target     Focus
	text       string
	generation uint64
	ready      bool
}

type hoverTipTick uint64

var buttonTips = map[string]string{
	"main-menu":   "Task menu (Ctrl-Space)",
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

func withShortcut(label, shortcut string) string {
	if shortcut == "" {
		return label
	}
	return label + " (" + shortcut + ")"
}

func shortcutLabel(key string) string {
	return strings.NewReplacer("CTRL+", "Ctrl-", "ALT+", "Alt-",
		"SHIFT+", "Shift-", "SUPER+", "Super-").Replace(strings.ToUpper(key))
}

func (w *Workspace) shortcutHint(action string) string {
	key := w.Definition.Shortcuts[action]
	if slices.Contains(w.Definition.IgnoredKeys, key) {
		return ""
	}
	if letter, ok := strings.CutPrefix(key, "ctrl+"); ok && w.Browser {
		if slices.Contains(w.Definition.Site.ReservedKeys, letter) ||
			!slices.Contains(w.Definition.Site.ControlKeys, letter) {
			return ""
		}
	}
	return shortcutLabel(key)
}

func (w *Workspace) buttonTip(target Focus) string {
	label := buttonTips[target.Kind]
	switch target.Kind {
	case "help":
		return withShortcut(label, w.shortcutHint("help"))
	case "quit":
		return withShortcut(label, w.shortcutHint("quit"))
	case "pane-config":
		return withShortcut(label, w.shortcutHint("config"))
	case "config":
		if w.WorkspaceFocus == "output" && !w.Definition.hasOutputOptions() {
			return withShortcut(label, w.shortcutHint("config"))
		}
	}
	return label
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
