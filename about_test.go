// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"
	"testing"

	"github.com/climit-cc/climit/event"
)

func TestAboutFromTerminalTitle(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Mouse = true
	w.Definition.About = "Compare counts for the same input."
	w.RepositoryURL = "https://github.com/example/counter"
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left})
	content := PlainText(w.Screen().Content)
	for _, text := range []string{
		"About 'Counter':", w.Definition.About, "[Visit climit.cc]", "[Project repository]",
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
	w.Definition.About = ""
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left})
	content = PlainText(w.Screen().Content)
	if strings.Contains(content, "[Project repository]") ||
		!strings.Contains(content, "this CLImit workspace") ||
		!strings.Contains(content, "[Visit climit.cc]") {
		t.Fatal("About dialog did not handle missing configuration")
	}
	w.Handle(event.Key{Code: event.KeyTab, Mod: event.ModShift})
	w.Handle(event.Key{Code: event.KeyEnter})
	if w.about != nil {
		t.Fatal("keyboard could not close About")
	}
}
