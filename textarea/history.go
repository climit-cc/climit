// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package textarea

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/yaml/bubbles/v2/key"
	"github.com/yaml/bubbles/v2/textarea"
)

const (
	maxHistoryEntries  = 64
	historyBudget      = 8 << 20
	editGroupTimeout   = 500 * time.Millisecond
	deleteGroupTimeout = 750 * time.Millisecond
)

type editKind uint8

const (
	separateEdit editKind = iota
	typingEdit
	backspaceEdit
	deleteEdit
	deleteBeforeCursorEdit
	deleteAfterCursorEdit
)

type editGroup struct {
	kind   editKind
	cursor textarea.Position
	last   time.Time
}

type revision struct {
	text string
	pos  textarea.Position
}

func (m *Model) revision() revision {
	return revision{m.Value(), textarea.Position{Row: m.Line(), Col: m.Column()}}
}

func remember(history []revision, entry revision) []revision {
	size := len(entry.text)
	start := len(history)
	for start > 0 && len(history)-start+1 < maxHistoryEntries &&
		size+len(history[start-1].text) <= historyBudget {
		start--
		size += len(history[start].text)
	}
	if start > 0 {
		history = slices.Clone(history[start:])
	}
	return append(history, entry)
}

func (m *Model) editKind(msg tea.Msg) editKind {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok || m.HasSelection() {
		return separateEdit
	}
	switch {
	case key.Matches(press, m.KeyMap.DeleteBeforeCursor):
		return deleteBeforeCursorEdit
	case key.Matches(press, m.KeyMap.DeleteAfterCursor):
		return deleteAfterCursorEdit
	case key.Matches(press, m.KeyMap.DeleteCharacterBackward):
		return backspaceEdit
	case key.Matches(press, m.KeyMap.DeleteCharacterForward):
		return deleteEdit
	case key.Matches(press, m.KeyMap.InsertNewline), press.Text != "":
		return typingEdit
	default:
		return separateEdit
	}
}

func (m *Model) record(before revision, kind editKind, now time.Time, repeat bool) {
	after := m.revision()
	if after.text == before.text {
		if after.pos != before.pos {
			m.group = editGroup{}
		}
		return
	}
	timeout := editGroupTimeout
	if kind != typingEdit {
		// The initial delay before key repeat can exceed the typing window.
		timeout = deleteGroupTimeout
	}
	withinTimeout := now.Sub(m.group.last) < timeout
	if kind != typingEdit && repeat {
		withinTimeout = true
	}
	continues := kind != separateEdit && m.group.kind == kind &&
		m.group.cursor == before.pos && withinTimeout
	if !continues {
		m.undo = remember(m.undo, before)
	}
	m.group = editGroup{kind: kind, cursor: after.pos, last: now}
	m.redo = nil
	m.editRevision++
}

// EditRevision changes whenever the input text changes.
func (m *Model) EditRevision() uint64 { return m.editRevision }

// SetValue replaces the input as one undoable edit.
func (m *Model) SetValue(text string) {
	before := m.revision()
	m.group = editGroup{}
	m.Model.SetValue(text)
	m.record(before, separateEdit, time.Time{}, false)
}

// InsertString inserts text as one undoable edit.
func (m *Model) InsertString(text string) {
	before := m.revision()
	m.group = editGroup{}
	m.Model.InsertString(text)
	m.record(before, separateEdit, time.Time{}, false)
}

// ResetHistory starts a new editing history at the current input.
func (m *Model) ResetHistory() {
	m.undo, m.redo = nil, nil
	m.group = editGroup{}
}

func (m *Model) CanUndo() bool { return len(m.undo) > 0 }
func (m *Model) CanRedo() bool { return len(m.redo) > 0 }

func (m *Model) Undo() bool { return m.restore(&m.undo, &m.redo) }
func (m *Model) Redo() bool { return m.restore(&m.redo, &m.undo) }

func (m *Model) restore(from, to *[]revision) bool {
	m.group = editGroup{}
	if len(*from) == 0 {
		return false
	}
	last := len(*from) - 1
	entry := (*from)[last]
	(*from)[last] = revision{}
	*from = (*from)[:last]
	*to = remember(*to, m.revision())
	m.Model.SetValue(entry.text)
	m.SetCursorPosition(entry.pos)
	m.editRevision++
	return true
}
