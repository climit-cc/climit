// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/climit-cc/climit"
	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/textarea"
)

func TestEmbeddedCLI(t *testing.T) {
	const config = `title: line-counter
layout: columns
layouts: [Columns, Rows]
split: {min: 0.2, default: 0.5, max: 0.8}
max-outputs: 2
outputs: [lines]
formats:
- {id: lines, label: Lines, flag: -l}
- {id: words, label: Words, args: [-w]}
options: [--total]
panels:
  output:
  - field: order
    label: Order
    choices: [default, ascending, descending]
    args: [--order, '{value}']
header: [{action: help, label: Guide}]
shortcuts: {config: ctrl+o}
help: |-
  Count words or lines.
  Ctrl-H - help pane
input: some words
`
	workspace, err := climit.New([]byte(config), func(_ context.Context, _ int, input string, args []string) (string, error) {
		return strings.Join(args, " ") + ": " + input, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	workspace.Handle(event.Size{Width: 110, Height: 25})
	apply := func(command climit.Command, want string) {
		t.Helper()
		if command == nil {
			t.Fatal("missing command")
		}
		workspace.Handle(command())
		if got := workspace.Panes[0].Raw; got != want {
			t.Fatalf("output = %q, want %q", got, want)
		}
	}
	apply(workspace.Init(), "-l: some words")
	workspace.SetFocus(climit.Focus{Kind: "format"})
	key := func(code rune) climit.Command { return workspace.Handle(event.Key{Code: code}) }
	key(event.KeyEnter)
	key(event.KeyDown)
	apply(key(event.KeyEnter), "-w: some words")
	workspace.SetFocus(climit.Focus{Kind: "pane-config"})
	key(event.KeyEnter)
	key(event.KeyDown)
	apply(key(event.KeyEnter), "-w --total: some words")
	key(event.KeyDown)
	key(event.KeyEnter)
	key(event.KeyDown)
	apply(key(event.KeyEnter), "-w --total --order ascending: some words")
	key(event.KeyEnter)
	key(event.KeyUp)
	apply(key(event.KeyEnter), "-w --total: some words")
	key(event.KeyEscape)
	workspace.SetFocus(climit.Focus{Kind: "main-menu"})
	key(event.KeyEnter)
	key(event.KeyDown)
	key(event.KeyDown)
	key(event.KeyEnter)
	got := climit.PlainText(workspace.Screen().Content)
	if strings.Contains(got, "[Guide]") {
		t.Fatal(got)
	}
	for _, want := range []string{"Count words or lines.", "SHORTCUTS", "Ctrl-H - help for shortcuts"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestDeclaredTextAndToggle(t *testing.T) {
	const config = `title: test
layout: rows
split: {min: 0.2, default: 0.5, max: 0.8}
max-outputs: 1
outputs: [words]
formats: [{id: words, label: Words, flag: -w}]
options: [strict]
toggle-args: {on: ['--{name}'], off: ['--no-{name}']}
panels:
  output:
  - {field: prefix, kind: text, label: Prefix, args: [--prefix, '{value}']}
`
	w, err := climit.New([]byte(config), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.OpenSide("output")
	w.Bindings.MoveSide(1)
	for _, want := range []string{"-w --strict", "-w --no-strict", "-w"} {
		w.Bindings.ActivateSide(-1)
		args, err := w.Bindings.PaneArgs(0)
		if err != nil || strings.Join(args, " ") != want {
			t.Fatalf("args %q, want %s (%v)", args, want, err)
		}
	}
	w.Bindings.MoveSide(1)
	w.Bindings.ActivateSide(-1)
	w.Handle(event.Paste{Content: "two words"})
	w.Handle(event.Key{Code: event.KeyEnter})
	args, err := w.Bindings.PaneArgs(0)
	if err != nil || !slices.Equal(args, []string{"-w", "--prefix", "two words"}) {
		t.Fatalf("text arguments %q: %v", args, err)
	}
}

func TestInputPasteLineEndings(t *testing.T) {
	const config = `title: test
layout: rows
split: {min: 0.2, default: 0.5, max: 0.8}
max-outputs: 1
outputs: [text]
formats: [{id: text, label: Text}]
`
	for name, newline := range map[string]string{"CR": "\r", "CRLF": "\r\n", "LF": "\n"} {
		t.Run(name, func(t *testing.T) {
			w, err := climit.New([]byte(config), nil)
			if err != nil {
				t.Fatal(err)
			}
			w.Handle(event.Size{Width: 80, Height: 20})
			w.SetFocus(climit.Focus{Kind: "input"})
			lines := []string{"a:", "  b:", "", "    c: d", ""}
			w.Handle(event.Paste{Content: strings.Join(lines, newline)})
			if got, want := w.Input.Value(), "a:\n  b:\n\n    c: d\n"; got != want {
				t.Fatalf("input = %q, want %q", got, want)
			}
			screen := climit.PlainText(w.Screen().Content)
			for _, line := range []string{"1 a:", "2   b:", "4     c: d"} {
				if !strings.Contains(screen, line) {
					t.Fatalf("missing input line %q in screen:\n%s", line, screen)
				}
			}
		})
	}
}

func TestRejectedShareKeepsBrowserSession(t *testing.T) {
	w := &climit.Workspace{}
	called := false
	w.SetHost(&climit.BrowserHost{ShareLoaded: func(string) { called = true }})
	w.Bindings.UnshareSession = func(string) ([]byte, error) { return []byte("invalid"), nil }
	w.Bindings.LoadSession = func([]byte) error { return errors.New("invalid session") }
	ok, cmd := w.ImportShare("https://example.org/#session=test")
	if !ok || cmd != nil || called || w.Notice.Text != "" || w.Status != "invalid session" {
		t.Fatalf("rejected share reported as loaded: status=%q notice=%q", w.Status, w.Notice.Text)
	}
}

func TestStartSessionExplicitInput(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "input.txt")
	if err := os.WriteFile(file, []byte("from a file"), 0600); err != nil {
		t.Fatal(err)
	}

	empty := ""
	stop := errors.New("stop before opening terminal")
	d := climit.Definition{Input: "example"}
	for _, tc := range []struct {
		source climit.StartInput
		want   string
	}{
		{climit.StartInput{Literal: &empty}, ""},
		{climit.StartInput{File: file}, "from a file"},
	} {
		open := func(input *textarea.Model) (*climit.SessionApplication[struct{}, struct{}], error) {
			if input.Value() != tc.want {
				t.Fatalf("startup input = %q, want %q", input.Value(), tc.want)
			}
			return nil, stop
		}
		if err := climit.StartSessionWithInput(&d, nil, nil, true, tc.source, open, nil); err != stop {
			t.Fatalf("startup returned %v", err)
		}
	}
}
