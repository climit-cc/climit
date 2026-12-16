package textarea

import (
	"strings"
	"testing"
	"time"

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

func TestInputHistoryRestoresTextAndCursor(t *testing.T) {
	m := New()
	m.SetValue("a\tb\n")
	m.ResetHistory()
	m.GotoTop()
	m.SetCursor(1)
	m.InsertString("\xff")
	if !m.Undo() || m.Value() != "a\tb\n" || m.Line() != 0 || m.Column() != 1 {
		t.Fatalf("undo did not restore input and cursor: %q at %d:%d",
			m.Value(), m.Line(), m.Column())
	}
	if !m.Redo() || m.Value() != "a\xff\tb\n" {
		t.Fatalf("redo did not restore the edit: %q", m.Value())
	}
	m.Undo()
	m.InsertString("c")
	if m.CanRedo() || m.Redo() {
		t.Fatal("new edit kept obsolete redo history")
	}
	m.ResetHistory()
	if m.CanUndo() {
		t.Fatal("new session retained the previous undo history")
	}
}

func TestInputHistoryGroupsTypingAndDeletion(t *testing.T) {
	m := New()
	m.Focus()
	now := time.Unix(0, 0)
	keys := func(text string) {
		for _, r := range text {
			msg := tea.KeyPressMsg{Code: r, Text: string(r)}
			if r == '\n' {
				msg = tea.KeyPressMsg{Code: tea.KeyEnter}
			}
			m, _ = m.update(msg, now)
			now = now.Add(100 * time.Millisecond)
		}
	}
	checkValue := func(want string) {
		t.Helper()
		if m.Value() != want {
			t.Fatalf("input = %q, want %q", m.Value(), want)
		}
	}

	keys("ab\n\nc")
	now = now.Add(editGroupTimeout)
	keys("def")
	for range 2 {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyBackspace}, now)
		now = now.Add(600 * time.Millisecond)
	}
	checkValue("ab\n\ncd")
	if m.EditRevision() != 10 {
		t.Fatal("grouping suppressed individual edit revisions")
	}
	m.Undo()
	checkValue("ab\n\ncdef")
	m.Undo()
	checkValue("ab\n\nc")
	m.Undo()
	checkValue("")
	m.Redo()
	checkValue("ab\n\nc")
	m.Redo()
	checkValue("ab\n\ncdef")
	m.Redo()
	checkValue("ab\n\ncd")
}

func TestInputHistoryGroupsRepeatedCtrlU(t *testing.T) {
	m := New()
	remaining := strings.Repeat("line\n", 9) + "line"
	original := remaining + strings.Repeat("\nline", 10)
	m.SetValue(original)
	m.ResetHistory()
	m.Focus()
	end := m.revision().pos
	ctrlU := tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}

	now := time.Unix(0, 0)
	m, _ = m.update(ctrlU, now)
	now = now.Add(600 * time.Millisecond)
	for i := range 19 {
		if i == 1 {
			ctrlU.IsRepeat = true
			now = now.Add(deleteGroupTimeout)
		}
		m, _ = m.update(ctrlU, now)
		now = now.Add(50 * time.Millisecond)
	}
	if m.Value() != remaining {
		t.Fatalf("Ctrl-U left %q, want %q", m.Value(), remaining)
	}

	now = now.Add(deleteGroupTimeout)
	ctrlU.IsRepeat = false
	m, _ = m.update(ctrlU, now)
	if !m.Undo() || m.Value() != remaining {
		t.Fatal("Ctrl-U after a pause did not start a separate undo step")
	}
	if !m.Undo() || m.Value() != original || m.revision().pos != end {
		t.Fatal("one Undo did not restore all ten lines and the cursor")
	}
	if !m.Redo() || m.Value() != remaining {
		t.Fatal("one Redo did not remove all ten lines")
	}
}

func TestInputHistorySeparatesCursorMovesAndPaste(t *testing.T) {
	m := New()
	m.Focus()
	now := time.Unix(0, 0)
	m, _ = m.update(tea.KeyPressMsg{Code: 'a', Text: "a"}, now)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft}, now)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight}, now)
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Text: "b"}, now)
	m, _ = m.update(tea.PasteMsg{Content: "paste"}, now)
	m, _ = m.update(tea.KeyPressMsg{Code: 'c', Text: "c"}, now)
	m.SetValue("")

	for _, want := range []string{"abpastec", "abpaste", "ab", "a", ""} {
		if !m.Undo() || m.Value() != want {
			t.Fatalf("undo restored %q, want %q", m.Value(), want)
		}
	}
}
