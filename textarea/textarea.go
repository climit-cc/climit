// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

// Package textarea configures the shared Bubbles editor for lossless text editing.
package textarea

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/climit-cc/climit/event"
	"github.com/yaml/bubbles/v2/textarea"
)

// Model keeps the TUI's editor interface around the upstream component.
type Model struct {
	textarea.Model
	undo, redo   []revision
	editRevision uint64
	group        editGroup
}

// New creates a byte-preserving editor with visible two-column tabs.
func New() Model {
	m := textarea.New()
	m.MaxHeight = 0
	m.MaxLines = 0
	m.MaxWidth = 0
	m.CharLimit = 0
	m.SetPreserveInput(true)
	// This constant contains only printable characters.
	_ = m.SetTabDisplay("⟶ ")
	return Model{Model: m}
}

// Update applies a Bubble Tea event.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	return m.update(msg, time.Now())
}

func (m Model) update(msg tea.Msg, now time.Time) (Model, tea.Cmd) {
	if !m.Focused() || event.IsBlink(msg) {
		next, cmd := m.Model.Update(msg)
		m.Model = next
		return m, cmd
	}
	before := m.revision()
	kind := m.editKind(msg)
	press, _ := msg.(tea.KeyPressMsg)
	next, cmd := m.Model.Update(msg)
	m.Model = next
	m.record(before, kind, now, press.IsRepeat)
	return m, cmd
}

// GotoTop moves the cursor and viewport to the first line.
func (m *Model) GotoTop() { m.SetCursorPosition(textarea.Position{}) }

// CursorPosition reports the logical line and column, independent of wrapping.
func (m *Model) CursorPosition() textarea.Position {
	return textarea.Position{Row: m.Line(), Col: m.Column()}
}

// SetCursor moves to a column in the current line.
func (m *Model) SetCursor(col int) { m.SetCursorColumn(col) }

// Click places the cursor using viewport-relative coordinates.
func (m *Model) Click(x, y int) {
	m.group = editGroup{}
	m.SetCursorPosition(m.PositionAt(x, y))
}

// Scroll moves the viewport without moving the cursor.
func (m *Model) Scroll(rows int) { m.ScrollContent(rows) }

// ScrollPosition reports the visible offset and wrapped document height.
func (m Model) ScrollPosition() (int, int) {
	return m.ScrollYOffset(), m.ContentHeight()
}

// Blink starts the editor cursor.
func Blink() any { return textarea.Blink() }

func (m *Model) Handle(msg any) event.Command {
	next, cmd := m.Update(event.Native(msg))
	*m = next
	return event.FromCommand(cmd)
}
func (m *Model) Focus() event.Command { return event.FromCommand(m.Model.Focus()) }

func (m *Model) Blur() {
	m.group = editGroup{}
	m.Model.Blur()
}
