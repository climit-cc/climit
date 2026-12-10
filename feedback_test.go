package climit

import (
	"errors"
	"strings"
	"testing"
)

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
