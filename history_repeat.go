// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "time"

const (
	historyRepeatDelay    = 400 * time.Millisecond
	historyRepeatInterval = 125 * time.Millisecond
)

type heldHistoryButton struct {
	action     string
	generation uint64
}

type historyRepeatTick uint64

func (w *Workspace) canRepeatHistory(action string) bool {
	if !w.Settings.Mouse || w.Bindings.Actions[action] != nil {
		return false
	}
	return action == "undo" && w.Input.CanUndo() ||
		action == "redo" && w.Input.CanRedo()
}

func (w *Workspace) repeatHistoryAfter(delay time.Duration) Command {
	tick := historyRepeatTick(w.heldHistory.generation)
	return After(delay, func(time.Time) any { return tick })
}

func (w *Workspace) pressInputButton(action string) Command {
	cmd := w.action(action)
	if !w.canRepeatHistory(action) {
		return cmd
	}
	w.heldHistory.action = action
	w.heldHistory.generation++
	return Batch(cmd, w.repeatHistoryAfter(historyRepeatDelay))
}

func (w *Workspace) repeatHistory(tick historyRepeatTick) Command {
	action := w.heldHistory.action
	if tick != historyRepeatTick(w.heldHistory.generation) || !w.canRepeatHistory(action) {
		return nil
	}
	cmd := w.action(action)
	if !w.canRepeatHistory(action) {
		w.heldHistory.action = ""
		return cmd
	}
	return Batch(cmd, w.repeatHistoryAfter(historyRepeatInterval))
}
