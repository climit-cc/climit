// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTerminalPointerSerializesShapeChanges(t *testing.T) {
	hovered := true
	pointer := terminalPointer{
		hovered: func() bool { return hovered },
		hand:    ansi.SetPointerShape("pointer"),
		reset:   ansi.SetPointerShape(""),
	}
	hand := pointer.update(nil)
	if hand == nil {
		t.Fatal("hover did not request a hand pointer")
	}
	hovered = false
	if pointer.update(nil) != nil {
		t.Fatal("reset was queued before the hand command was processed")
	}
	message := hand()
	if message != (tea.RawMsg{Msg: "\x1b]22;pointer\x07"}) {
		t.Fatalf("unexpected hand pointer message: %#v", message)
	}
	reset := pointer.update(message)
	if reset == nil || reset() != (tea.RawMsg{Msg: "\x1b]22;\x07"}) {
		t.Fatal("terminal pointer was not reset after leaving the control")
	}
	if pointer.update(reset()) != nil {
		t.Fatal("pointer reset was queued a second time")
	}
}
