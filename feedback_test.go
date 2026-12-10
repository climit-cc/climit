package climit

import (
	"strings"
	"testing"
)

func TestShareStatusExpiry(t *testing.T) {
	w := &Workspace{}
	w.copyGeneration = 2
	cmd := w.Handle(copyResult{kind: CopyLink, generation: 2, text: strings.Repeat("a", 8193)})
	if cmd == nil || w.Notice.Text != "Copied" || !strings.HasPrefix(w.Status, "Long link") {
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
