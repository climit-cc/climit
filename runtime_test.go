// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestEditorProcessStartsVimOnInputLine(t *testing.T) {
	path := "input file.yaml"
	for _, tc := range []struct {
		editor string
		line   int
		script string
		extra  []string
	}{
		{"vim", 5, `vim "$2" "$1"`, []string{"+5"}},
		{"nvim -u NONE", 5, `nvim "$2" -u NONE "$1"`, []string{"+5"}},
		{`"/path with spaces/vim" --`, 5, `"/path with spaces/vim" "$2" -- "$1"`, []string{"+5"}},
		{"nano", 5, `nano "$1"`, nil},
		{"vim", 0, `vim "$1"`, nil},
	} {
		args := append([]string{"sh", "-c", tc.script, "editor", path}, tc.extra...)
		if got := editorProcess(tc.editor, path, tc.line).Args; !slices.Equal(got, args) {
			t.Errorf("editorProcess(%q, %d) = %q, want %q", tc.editor, tc.line, got, args)
		}
	}
}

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
