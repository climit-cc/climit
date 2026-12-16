package climit

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/climit-cc/climit/event"
)

func TestCtrlCCopiesAndConfirmationExpires(t *testing.T) {
	w := layoutWorkspace()
	w.SetFocus(Focus{Kind: "input"})
	w.Input.SetValue("input text")
	w.Panes[0].Raw = "output text"
	var copies []string
	w.Host = &BrowserHost{Copy: func(text string) error {
		copies = append(copies, text)
		return nil
	}}
	saved := false
	w.Bindings.Save = func() error { saved = true; return nil }
	key := event.Key{Code: 'c', Mod: event.ModCtrl}
	copyPane := func(want string) {
		t.Helper()
		cmd := w.Handle(key)
		batch, ok := cmd().(tea.BatchMsg)
		if !ok || len(batch) != 2 {
			t.Fatal("Ctrl-C did not schedule a copy and a confirmation timeout")
		}
		old := confirmNoticeTick(w.confirmNotice.generation)
		w.Handle(batch[0]())
		w.Handle(old)
		if copies[len(copies)-1] != want || w.confirmNotice.stage != 0 {
			t.Fatalf("wrong pane copied or stale timer advanced: %q", copies)
		}
		footer := strings.Split(PlainText(w.Screen().Content), "\n")[w.Height-1]
		if !strings.HasPrefix(footer, "Pane Copied. Press Ctrl-C again to exit.") {
			t.Fatalf("wrong status message: %q", footer)
		}
	}
	copyPane("input text")
	tick := confirmNoticeTick(w.confirmNotice.generation)
	for range 3 {
		w.Handle(tick)
		if !w.QuitPending {
			t.Fatal("confirmation ended before the notice faded")
		}
	}
	w.Handle(tick)
	if w.QuitPending || w.confirmNotice.Text != "" || saved {
		t.Fatal("expired confirmation can still quit")
	}
	w.SetFocus(Focus{Kind: "output"})
	copyPane("output text")
	if cmd := w.Handle(key); cmd == nil || !event.IsQuit(cmd()) || !saved {
		t.Fatal("second Ctrl-C during the confirmation did not save and quit")
	}
}

func TestCtrlLFocusesAndConfirmationExpires(t *testing.T) {
	w := layoutWorkspace()
	w.Definition.Shortcuts["clear"] = "ctrl+l"
	w.SetFocus(Focus{Kind: "output"})
	w.Input.SetValue("input text")
	key := event.Key{Code: 'l', Mod: event.ModCtrl}
	const prompt = "INPUT Focused. Press Ctrl-L again to Clear."
	focusInput := func() {
		t.Helper()
		if cmd := w.Handle(key); cmd == nil ||
			w.Focus.Kind != "input" || w.Input.Value() != "input text" {
			t.Fatal("Ctrl-L did not focus input and preserve its text")
		}
		footer := strings.Split(PlainText(w.Screen().Content), "\n")[w.Height-1]
		if !strings.HasPrefix(footer, prompt) {
			t.Fatalf("wrong status message: %q", footer)
		}
	}

	focusInput()
	tick := confirmNoticeTick(w.confirmNotice.generation)
	for range 4 {
		w.Handle(tick)
	}
	if w.confirmNotice.Text != "" {
		t.Fatal("clear confirmation did not fade")
	}
	focusInput()
	w.Handle(event.Key{Code: event.KeyEscape})
	focusInput()
	w.Handle(key)
	if w.Input.Value() != "" || !w.Input.Undo() || w.Input.Value() != "input text" {
		t.Fatal("second Ctrl-L did not clear input as an undoable edit")
	}
}

func TestBrowserOpenFeedback(t *testing.T) {
	w := &Workspace{Status: "Edited; output stale"}
	w.OpenURL("https://example.org", func(string) error { return nil })
	if w.Notice.Text != "Opening browser..." {
		t.Fatal("missing browser-open progress")
	}
	if cmd := w.Handle(openResult{}); cmd == nil ||
		w.Notice.Text != "Browser open request sent" {
		t.Fatal("browser-open confirmation did not schedule a fade")
	}
	for range 4 {
		w.Handle(NoticeTick(w.Notice.generation))
	}
	if w.Notice.Text != "" || w.Status != "Edited; output stale" {
		t.Fatalf("notice = %q, status = %q", w.Notice.Text, w.Status)
	}

	w.OpenURL("https://example.org", func(string) error { return nil })
	w.Handle(openResult{err: errors.New("launcher failed")})
	if w.Notice.Text != "" || !strings.Contains(w.Status, "launcher failed") {
		t.Fatalf("notice = %q, status = %q", w.Notice.Text, w.Status)
	}
}

func TestShareStatusExpiry(t *testing.T) {
	w := &Workspace{}
	w.copyGeneration = 2
	cmd := w.Handle(copyResult{kind: CopyLink, generation: 2, text: strings.Repeat("a", 8193)})
	if cmd == nil || w.Notice.Text != "Share URL copied" || !strings.HasPrefix(w.Status, "Long link") {
		t.Fatal("missing notice or long-link warning")
	}
	expired := shareStatusExpired{2, w.Status}
	w.Handle(expired)
	if w.Status != "Ready" {
		t.Fatal("confirmation did not expire")
	}
	w.Status = "Newer status"
	w.Handle(expired)
	if w.Status != "Newer status" {
		t.Fatal("expiry replaced newer status")
	}
	w.Status = expired.status
	w.copyGeneration++
	w.Handle(expired)
	if w.Status != expired.status {
		t.Fatal("old expiry cleared a newer copy")
	}
}
