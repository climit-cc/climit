// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/textarea"
)

func TestMainMenuTextFiles(t *testing.T) {
	w := layoutWorkspace()
	w.Definition.Shortcuts["help"] = "ctrl+h"
	w.Settings.Mouse = true
	dir := t.TempDir()
	t.Chdir(dir)
	input := "input.txt"
	output := filepath.Join(dir, "output.yaml")
	if err := os.WriteFile(input, []byte("original\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	w.Handle(event.Key{Code: event.KeySpace, Mod: event.ModCtrl})
	if w.Menu != "main" {
		t.Fatal("Ctrl-Space did not open the task menu")
	}
	menu := w.mainMenuView()
	want := []string{"About", "Options", "Shortcuts (Ctrl-H)", "Open (Ctrl-O)", "Save", "Save to (Ctrl-S)", "Show CLI cmd"}
	if !slices.Equal(menu.Choices, want) || !menu.Disabled[menuSave] {
		t.Fatalf("unexpected menu: %+v", menu)
	}
	w.Handle(event.Pointer{
		Kind: event.Motion, Button: event.NoButton,
		X: menu.Rect.X + 2, Y: menu.Rect.Y + menuOpen + 1,
	})
	if w.hoverTip.text != "Open (Ctrl-O)" {
		t.Fatalf("Open hover tip = %q", w.hoverTip.text)
	}
	w.Choice = menuOpen
	w.mainMenuKey("down")
	if w.Choice != menuSaveTo {
		t.Fatal("keyboard selected disabled Save")
	}
	w.chooseMainMenu(menuOpen)
	w.textFile.field.SetValue(input)
	w.textFile.focusOpen(openPath)
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	if w.Input.Value() != "original\n" || w.mainMenuView().Disabled[menuSave] {
		t.Fatal("open did not load input and activate Save")
	}
	if choices := w.mainMenuView().Choices; choices[menuSave] != "Save (Ctrl-S)" || choices[menuSaveTo] != "Save to" {
		t.Fatalf("after Open, menu choices = %q", choices)
	}
	w.Input.SetValue("edited\n")
	w.SetFocus(Focus{Kind: "output", Slot: 0})
	if choices := w.mainMenuView().Choices; choices[menuOpen] != "Open" || choices[menuSaveTo] != "Save to (Ctrl-S)" {
		t.Fatalf("with output focused, menu choices = %q", choices)
	}
	w.Panes[0].SetContent("raw output\n")
	w.Handle(w.chooseMainMenu(menuSave)())
	if data, err := os.ReadFile(input); err != nil || string(data) != "edited\n" {
		t.Fatalf("Save wrote %q, %v", data, err)
	}
	if info, err := os.Stat(input); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("Save changed the file permissions: %v, %v", info, err)
	}
	w.chooseMainMenu(menuSaveTo)
	w.textFile.field.SetValue(output)
	w.Handle(w.submitTextFile()())
	if data, err := os.ReadFile(output); err != nil || string(data) != "raw output\n" {
		t.Fatalf("Save to wrote %q, %v", data, err)
	}
	if w.openedText.path != input || w.Focus.Kind != "output" {
		t.Fatal("export changed the opened file or focus")
	}
	w.Input.SetValue("unwritten")
	w.chooseMainMenu(menuOpen)
	if w.textFile.field.Value() != "input.txt" {
		t.Fatal("Open did not prepopulate the opened filename")
	}
	w.Handle(w.browseTextFiles()())
	w.Handle(event.Key{Code: event.KeyDown})
	if cmd := w.Handle(event.Key{Code: event.KeyEnter}); cmd != nil || !w.textFile.confirm {
		t.Fatal("Open did not confirm replacing edited input")
	}
	if w.textFile.field.Value() != "input.txt" || w.textFile.picker == nil {
		t.Fatal("picker did not retain focus and preserve the filename field during confirmation")
	}
	w.textFile = nil
	w.chooseMainMenu(menuSaveTo)
	w.textFile.field.SetValue(output)
	if cmd := w.submitTextFile(); cmd != nil || !w.textFile.confirm {
		t.Fatal("Save to did not confirm overwriting the destination")
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	if data, err := os.ReadFile(output); err != nil || string(data) != "raw output\n" {
		t.Fatalf("cancel changed the export: %q, %v", data, err)
	}
	w.chooseMainMenu(menuOpen)
	missing := filepath.Join(dir, "missing.txt")
	w.submitTextPath(missing) // Confirm replacing the edited input.
	w.Handle(w.submitTextPath(missing)())
	if w.textFile.message == "" || w.Input.Value() != "unwritten" || w.openedText.path != input {
		t.Fatal("failed Open did not preserve the input and file association")
	}
}

func TestTaskMenuStartsWithShareAndBrowser(t *testing.T) {
	w := layoutWorkspace()
	w.Definition.Header = []HeaderAction{
		{Action: "web", Label: "Web", TerminalOnly: true},
		{Action: "share", Label: "Share"},
	}
	w.Bindings.EncodeSession = func() ([]byte, error) { return nil, nil }
	w.Bindings.ShareSession = func([]byte, string) (string, error) {
		return "https://example.org/#session=example", nil
	}
	if header := strings.SplitN(PlainText(w.Screen().Content), "\n", 2)[0]; !strings.Contains(header, "[↗]  [↑]") {
		t.Fatalf("missing browser and share glyphs in %q", header)
	}
	w.openMainMenu()
	menu := w.mainMenuView()
	if !slices.Equal(menu.Choices[:3], []string{"Share URL", "Browser view", "About"}) {
		t.Fatalf("unexpected task menu order: %q", menu.Choices)
	}
	if w.mainMenuKey("enter") == nil || w.Status != "Copying session URL..." || w.Menu != "" {
		t.Fatal("first task menu entry did not start copying the share URL")
	}
	w.Settings.Mouse = true
	w.openMainMenu()
	open := w.HandlePointer(event.Pointer{
		Kind: event.Press, Button: event.Left, X: menu.Rect.X + 2, Y: menu.Rect.Y + 2,
	})
	if open == nil || w.Notice.Text != "Opening browser..." || w.Menu != "" {
		t.Fatal("second task menu entry did not start opening the browser")
	}
	w.Browser = true
	if choices := w.mainMenuView().Choices; !slices.Equal(choices[:2], []string{"Share URL", "About"}) {
		t.Fatalf("unexpected browser task menu order: %q", choices)
	}
}

func TestPreviewCommandUsesOpenedFile(t *testing.T) {
	w := layoutWorkspace()
	w.Input.SetValue("buffer contents")
	cwd := t.TempDir()
	binary := filepath.Join(cwd, "counter")
	command, err := w.previewInputCommand(binary, cwd, []string{"-j"})
	if err != nil || command != "<<<$'buffer contents' ./counter -j" {
		t.Fatalf("preview without Open: %q, %v", command, err)
	}
	w.openedText.path = filepath.Join(cwd, "input file.txt")
	command, err = w.previewInputCommand(binary, cwd, []string{"-j"})
	if err != nil || command != "./counter -j "+shellQuote(w.openedText.path) {
		t.Fatalf("preview after Open: %q, %v", command, err)
	}
	w.openedText.path = "input file.txt"
	command, err = w.previewInputCommand(binary, cwd, []string{"-j"})
	if err != nil || command != "./counter -j 'input file.txt'" {
		t.Fatalf("preview after opening a relative path: %q, %v", command, err)
	}
	w.openedText.path = "-input.txt"
	command, err = w.previewInputCommand(binary, cwd, []string{"-j"})
	if err != nil || command != "./counter -j ./-input.txt" {
		t.Fatalf("preview for a browser filename starting with a dash: %q, %v", command, err)
	}
}

func TestOpenPickerStartsInWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("nested", 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("nested", "doc.yaml")
	if err := os.WriteFile(path, []byte("nested text\nlast line"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := layoutWorkspace()
	w.Handle(event.Key{Code: 'o', Mod: event.ModCtrl})
	if w.textFile == nil || w.textFile.action != "Open" {
		t.Fatal("Ctrl-O did not open a file dialog from Input")
	}
	if d := w.textFile; d.focus != openBrowse || d.field.Focused() || d.filters.Focused() {
		t.Fatal("Open did not initially focus Browse files")
	}
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	if w.textFile != nil || w.Input.Value() != "nested text\nlast line" || w.Input.Line() != 0 || w.Input.Column() != 0 {
		t.Fatal("picker did not open the file at the beginning")
	}
	if w.openedText.path != path {
		t.Fatalf("picker stored path %q, want %q", w.openedText.path, path)
	}
	w.chooseMainMenu(menuOpen)
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	cwd, err := os.Getwd()
	if err != nil || w.textFile.picker.directory != cwd {
		t.Fatalf("picker reopened in %q, want current directory %q, error %v", w.textFile.picker.directory, cwd, err)
	}
}

func TestOpenPickerFiltersCanBeEdited(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("note.txt", []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("config.YAML", []byte("key: value"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".hidden.yaml", []byte("key: hidden"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("aaa", 0o700); err != nil {
		t.Fatal(err)
	}
	w := layoutWorkspace()
	definition, err := DecodeDefinition([]byte(minimalDefinition + "open-filters: [.yaml, .yml, .ys, .json]\n"))
	if err != nil {
		t.Fatal(err)
	}
	w.Definition.OpenFilters = definition.OpenFilters
	w.chooseMainMenu(menuOpen)
	if w.textFile.filters.Value() != ".yaml .yml .ys .json" {
		t.Fatal("Open did not use the configured filters")
	}
	w.Handle(w.browseTextFiles()())
	viewFilters := PlainText(w.textFileView().Body)
	visible := strings.Index(viewFilters, "config.YAML")
	hidden := strings.Index(viewFilters, ".hidden.yaml")
	directory := strings.Index(viewFilters, "aaa/")
	if strings.Contains(viewFilters, "note.txt") || visible < 0 || hidden <= visible || directory <= hidden {
		t.Fatalf("picker did not list visible files, hidden files, and directories in order:\n%s", viewFilters)
	}
	if err := os.Remove("config.YAML"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(".hidden.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("aaa"); err != nil {
		t.Fatal(err)
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	w.textFile.filters.SetValue("txt, *.yaml")
	w.textFile.focusOpen(openFilters)
	cmd := w.Handle(event.Key{Code: event.KeyEnter})
	if cmd == nil || w.textFile == nil || w.textFile.picker == nil {
		t.Fatal("Enter in Browse filters did not open the picker")
	}
	w.Handle(cmd())
	if w.Settings.OpenFilters == nil || *w.Settings.OpenFilters != ".txt *.yaml" ||
		w.textFile.filters.Value() != ".txt *.yaml" {
		t.Fatal("filters were not normalized in the field and session")
	}
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	if w.textFile != nil || filepath.Base(w.openedText.path) != "note.txt" {
		t.Fatal("picker did not apply the edited filters")
	}
	w.chooseMainMenu(menuOpen)
	w.Settings.Mouse = true
	view := w.textFileView()
	styledLines := strings.Split(view.Body, "\n")
	if !strings.Contains(styledLines[5], ansi.ResetStyle+restoreMenuBackground+" ") {
		t.Fatal("button styling reset did not restore the dialog background")
	}
	lines := strings.Split(PlainText(view.Body), "\n")
	clearX := strings.Index(lines[5], "[Clear filters]")
	if len(lines) != view.Rect.H || !strings.HasPrefix(lines[0], "╭") ||
		!strings.HasPrefix(lines[len(lines)-1], "╰") ||
		strings.Trim(lines[1], "│ ") != "[Browse files]" ||
		!strings.HasPrefix(strings.TrimPrefix(lines[3], "│"), "Browse filters:") ||
		strings.Trim(lines[5], "│ ") != "[Clear filters] [Default filters]" ||
		strings.Trim(lines[7], "│ ") != "or" ||
		!strings.HasPrefix(strings.TrimPrefix(lines[9], "│"), "Open file:") ||
		strings.Trim(lines[11], "│ ") != "[Open] [Cancel]" {
		t.Fatalf("unexpected Open dialog layout:\n%s", PlainText(view.Body))
	}
	w.Handle(event.Pointer{Kind: event.Press, Button: event.Left, X: view.Rect.X + clearX, Y: view.Rect.Y + 5})
	if w.textFile.filters.Value() != "" || w.textFile.focus != openFilters {
		t.Fatal("Clear did not reset the filters and focus the field")
	}
	if w.Settings.OpenFilters == nil || *w.Settings.OpenFilters != "" {
		t.Fatal("cleared filters were not recorded as an explicit empty preference")
	}
	w.Handle(w.browseTextFiles()())
	w.Handle(w.Handle(event.Key{Code: event.KeyEnter})())
	if w.textFile != nil || filepath.Base(w.openedText.path) != "note.txt" {
		t.Fatal("empty filters did not allow the text file")
	}
	w.chooseMainMenu(menuOpen)
	w.textFile.focusOpen(openDefaultFilters)
	w.activateOpen()
	if w.Settings.OpenFilters != nil || w.textFile.filters.Value() != ".yaml .yml .ys .json" {
		t.Fatal("Default Filters did not restore the definition defaults")
	}
}

func TestOpenFilterPatterns(t *testing.T) {
	normalized := normalizeOpenFilters("yaml foo.* .json")
	if normalized != ".yaml foo.* .json" {
		t.Fatalf("wrong normalized filters: %q", normalized)
	}
	filters := strings.Fields(normalized)
	for name, want := range map[string]bool{
		"FOO.txt": true, "a.yaml": true, "a.json": true, "xfoo.txt": false, "foo": false,
	} {
		if got := matchesTextFilter(name, filters); got != want {
			t.Errorf("matchesTextFilter(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestOpenDialogFieldBackgroundAndButtonHover(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Mouse = true
	w.chooseMainMenu(menuOpen)
	for _, field := range []FieldInput{w.textFile.field, w.textFile.filters} {
		if field.Styles().Focused.Text.GetBackground() != ansi.IndexedColor(0) ||
			field.Styles().Blurred.Placeholder.GetBackground() != ansi.IndexedColor(0) {
			t.Fatal("editable field does not have a black background")
		}
	}
	view := w.textFileView()
	w.Handle(event.Pointer{Kind: event.Motion, X: view.Rect.X + 2, Y: view.Rect.Y + 11})
	if w.hover != (Focus{Kind: "text-file-button", Slot: openSubmit}) ||
		w.textFileView().Body == view.Body {
		t.Fatal("hovering Open did not highlight the button")
	}
	w.Handle(event.Pointer{Kind: event.Motion, X: view.Rect.X, Y: view.Rect.Y})
	if w.textFileView().Body != view.Body {
		t.Fatal("the button stayed highlighted after moving off it")
	}
}

func TestTerminalInputRecordsOpenedFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("input file.yaml", []byte("key: value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := layoutWorkspace()
	input, explicit, opened, err := w.Definition.terminalInput("input file.yaml", false)
	if err != nil || !explicit || input.Value() != "key: value\n" {
		t.Fatalf("startup input = %v, explicit = %v, error = %v", input, explicit, err)
	}
	if opened.path != "input file.yaml" || opened.baseline != input.Value() {
		t.Fatalf("opened file = %+v, want relative path %q", opened, "input file.yaml")
	}
	_, _, opened, err = w.Definition.terminalInput("input file.yaml", true)
	if err != nil || opened.path != "" {
		t.Fatalf("example input should not have an opened file: %+v, %v", opened, err)
	}
}

func TestTerminalSessionUsesStartupFileForSaveAndPreview(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	name := "startup file.yaml"
	if err := os.WriteFile(name, []byte("key: original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := layoutWorkspace()
	open := func(input *textarea.Model) (*SessionApplication[SessionDocument[struct{}], struct{}], error) {
		input.SetValue("saved session")
		w.Input = input
		return &SessionApplication[SessionDocument[struct{}], struct{}]{
			Workspace: w,
			state:     &SessionDocument[struct{}]{Input: "saved session"},
			adapter: SessionAdapter[SessionDocument[struct{}], struct{}]{
				Document: func(d *SessionDocument[struct{}]) *SessionDocument[struct{}] { return d },
			},
		}, nil
	}
	started, err := prepareTerminalSession(w.Definition, []string{"--", name}, nil, true, StartInput{}, open, nil)
	if err != nil {
		t.Fatal(err)
	}
	if started.Input.Value() != "key: original\n" || started.mainMenuView().Disabled[menuSave] {
		t.Fatal("startup file did not replace the restored session and enable Save")
	}
	preview, err := started.previewInputCommand(filepath.Join(dir, "go-yaml"), dir, []string{"-J"})
	if err != nil || preview != "./go-yaml -J "+shellQuote(name) {
		t.Fatalf("preview = %q, error = %v", preview, err)
	}
	started.Input.SetValue("key: edited\n")
	started.Handle(started.Handle(event.Key{Code: 's', Mod: event.ModCtrl})())
	if data, err := os.ReadFile(name); err != nil || string(data) != "key: edited\n" {
		t.Fatalf("saved %q, %v", data, err)
	}
}

func TestControlSSavesToWhenNoFileOrOutputFocused(t *testing.T) {
	w := layoutWorkspace()
	w.Input.SetValue("input contents")
	key := event.Key{Code: 's', Mod: event.ModCtrl}
	w.Handle(key)
	if w.textFile == nil || w.textFile.action != "Save to" || w.textFile.text != "input contents" {
		t.Fatal("Ctrl-S did not export the input without an opened file")
	}
	w.Handle(event.Key{Code: event.KeyEscape})
	w.openedText.path = "input.yaml"
	w.SetFocus(Focus{Kind: "output", Slot: 0})
	w.Panes[0].SetContent("output contents")
	w.Handle(key)
	if w.textFile == nil || w.textFile.text != "output contents" {
		t.Fatal("Ctrl-S did not export the focused output")
	}
}
