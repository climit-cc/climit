package textarea

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLosslessInput(t *testing.T) {
	input := strings.Repeat("key: \"a\tb\"\r\n", 150) + "invalid: \xff\xfe\n"
	m := New()
	m.CharLimit = 0
	m.SetValue(input)
	if m.Value() != input {
		t.Fatal("input changed or truncated")
	}
	m.CursorEnd()
	m.InsertString("tail\t")
	if !strings.Contains(m.Value(), "\xff\xfe") || !strings.Contains(m.Value(), "tail\t") {
		t.Fatal("editing lost bytes")
	}
}

func TestBracketedPastePreservesBytes(t *testing.T) {
	m := New()
	m.CharLimit = 0
	m.Focus()
	input := "key:\r\n\tvalue: \xff\x00\n"
	m, _ = m.Update(tea.PasteMsg{Content: input})
	if m.Value() != input {
		t.Fatalf("paste changed bytes: %q", m.Value())
	}
}
