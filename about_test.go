// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"
	"testing"

	"github.com/climit-cc/climit/event"
)

func TestAboutFromTerminalMenu(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Mouse = true
	w.RepositoryURL = "https://github.com/example/counter"
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left})
	if w.about != nil || w.Menu != "" {
		t.Fatal("title is clickable")
	}
	if !strings.Contains(PlainText(w.Screen().Content), "[≡]") {
		t.Fatal("hamburger is missing its brackets")
	}
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left, X: w.menuColumn() + 2})
	w.Handle(event.Key{Code: event.KeyEnter})
	content := PlainText(w.Screen().Content)
	for _, text := range []string{
		"About 'Counter':", "this CLImiT workspace", "[Visit climit.cc]", "[Project repository]",
	} {
		if !strings.Contains(content, text) {
			t.Errorf("About dialog is missing %q", text)
		}
	}
	if w.about == nil || len(w.about.links) != 3 ||
		w.about.links[0].url != w.RepositoryURL || w.about.links[1].url != climitURL {
		t.Fatal("About dialog did not use the configured link targets")
	}
	for y, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "About 'Counter':") {
			if column := strings.Index(line, "[Close]"); column >= 0 {
				w.Handle(event.Pointer{Kind: event.Press, Button: event.Left,
					X: DisplayWidth(line[:column]), Y: y})
			}
			break
		}
	}
	if w.about != nil || !strings.Contains(PlainText(w.Screen().Content), "OUTPUT-1") {
		t.Fatal("closing About did not return to the workspace")
	}

	w.RepositoryURL = ""
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left, X: w.menuColumn()})
	w.Handle(event.Key{Code: event.KeyEnter})
	content = PlainText(w.Screen().Content)
	if strings.Contains(content, "[Project repository]") ||
		!strings.Contains(content, "this CLImiT workspace") ||
		!strings.Contains(content, "[Visit climit.cc]") {
		t.Fatal("About dialog did not handle missing configuration")
	}
	w.Handle(event.Key{Code: event.KeyTab, Mod: event.ModShift})
	w.Handle(event.Key{Code: event.KeyEnter})
	if w.about != nil {
		t.Fatal("keyboard could not close About")
	}
}

func TestConfiguredAboutContentAndLinks(t *testing.T) {
	w := layoutWorkspace()
	w.RepositoryURL = "https://example.org/default"
	w.Definition.About = "Compare counts.\n\nSee also:\n* https://example.org/counter\nhttps://climit.cc"
	w.openAbout()
	content := PlainText(w.Screen().Content)
	for _, line := range strings.Split(w.Definition.About, "\n") {
		if !strings.Contains(content, line) {
			t.Errorf("About dialog is missing %q", line)
		}
	}
	if w.about.title != "" || len(w.about.links) != 3 ||
		w.about.links[0].url != "https://example.org/counter" ||
		w.about.links[1].url != "https://climit.cc" ||
		w.about.links[2].label != "[Close]" {
		t.Fatalf("unexpected About content: %+v", w.about)
	}
	layout := w.about.layout(w.Width, w.Height)
	x := layout.rect.X + 1
	y := layout.rect.Y + 2 + layout.linkRows[0]
	if got := w.about.hit(layout, x, y); got != 0 {
		t.Fatalf("first About link hit = %d, want 0", got)
	}
}
