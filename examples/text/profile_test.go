// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/climit-cc/climit/event"

	tui "github.com/climit-cc/climit"
	"github.com/climit-cc/climit/examples/text"
	"github.com/climit-cc/climit/profile"
)

// A new flag needs one panel entry to participate in editing, persistence,
// startup argument parsing, processing and settings transfers.
func TestDefinitionOnlyFlag(t *testing.T) {
	extra := []byte("  - {field: tag, label: Tag, choices: [default, one, two], args: [--tag, '{value}'], group: Options}\n")
	def := bytes.Replace(text.Definition, []byte("  - {heading: API"), append(extra, []byte("  - {heading: API")...), 1)
	p, err := profile.New(def, profile.Services{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(p.SettingsKeys("Options"), "tag") {
		t.Fatal("tag missing from settings transfers")
	}
	flags, file, err := p.SplitInputArgs([]string{"--tag", "one", "notes.txt"})
	if err != nil || file != "notes.txt" || !slices.Equal(flags, []string{"--tag", "one"}) {
		t.Fatal(flags, file, err)
	}
	t.Chdir(t.TempDir())
	w, err := p.Open(p.NewInput(), profile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.StopPanes()
	w.OpenSide("output")
	w.Panes[0].SelectedControl = w.OutputPanel(false).FieldID("tag", 0)
	w.ActivateSide()
	w.Choice = 2
	w.SelectMenu()
	argv, err := w.Bindings.PaneArgs(0)
	if err != nil || !slices.Equal(argv, []string{"--upper", "--tag", "two"}) {
		t.Fatal(argv, err)
	}
	restored, err := p.Open(p.NewInput(), profile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	argv, err = restored.Bindings.PaneArgs(0)
	if err != nil || !slices.Contains(argv, "two") {
		t.Fatal(argv, err)
	}
}

func TestMethodSelectorAndConditionalPlugin(t *testing.T) {
	w := fixture(t)
	w.OpenSide("output")
	for index, want := range []string{"--words", "--lines"} {
		w.Panes[0].SelectedControl = w.OutputPanel(false).FieldID("method", 0)
		w.ActivateSide()
		w.Choice = index + 1
		w.SelectMenu()
		args, err := w.Bindings.PaneArgs(0)
		if err != nil || !slices.Equal(args, []string{"--plain", want}) {
			t.Fatal(args, err)
		}
	}
	control := func(field string) (tui.PluginControl, bool) {
		for _, c := range w.PluginControls() {
			if c.Field == field && c.API == "decorate" {
				return c, true
			}
		}
		return tui.PluginControl{}, false
	}
	state, ok := control("state")
	if !ok {
		t.Fatal("plugin missing")
	}
	w.ActivatePlugin(state)
	if _, ok := control("suffix"); ok {
		t.Fatal("suffix available for brackets")
	}
	style, ok := control("style")
	if !ok {
		t.Fatal("missing style selector")
	}
	w.ActivatePlugin(style)
	w.SetPluginValue("quotes")
	if _, ok := control("suffix"); !ok {
		t.Fatal("suffix unavailable for quotes")
	}
	args, err := w.Bindings.PaneArgs(0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := text.Process("one\ntwo", args)
	if err != nil || out != `"2"` {
		t.Fatal(out, err, args)
	}
}

func TestSessionBytesAndLegacyFields(t *testing.T) {
	w := fixture(t)
	for _, input := range []string{"", "x", "x\n", "x\n\n", "x\r\n", "\x00\xff", "\n  indented\n"} {
		w.Input.SetValue(input)
		w.Bindings.Result(tui.Result{Slot: 0, Text: input})
		data, err := w.Bindings.EncodeSession()
		if err != nil {
			t.Fatal(err)
		}
		if err = w.Bindings.LoadSession(data); err != nil {
			t.Fatal(err, string(data))
		}
		if w.Input.Value() != input || w.Bindings.OutputText(0) != input {
			t.Fatalf("lost bytes %q, input %q, output %q in %q", input, w.Input.Value(), w.Bindings.OutputText(0), data)
		}
	}
	if err := w.Bindings.LoadSession([]byte("version: 2\nlayout: rows\noutput: upper\noptions: {--trim: true}\n")); err != nil {
		t.Fatal(err)
	}
	args, err := w.Bindings.PaneArgs(0)
	if err != nil || !slices.Equal(args, []string{"--upper", "--trim"}) {
		t.Fatal(args, err)
	}
	for _, invalid := range []string{"outputs: []", "layout: rows\noutputs: {1: {format: missing}}", "layout: rows\noutputs: {1: {plugin: {}, plugins: {}}}", "layout: rows\noutputs: {1: {words: typo}}"} {
		if err := w.Bindings.ValidateSession([]byte(invalid)); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}

func TestSharePasteAndInvalidLinks(t *testing.T) {
	w := fixture(t)
	w.ShareBaseURL = "https://example.org/text/"
	w.Input.SetValue("hello\n世界\n")
	link, err := w.SessionURL()
	if err != nil {
		t.Fatal(err)
	}
	w.Input.SetValue("replacement")
	ok, _ := w.ImportShare(link)
	if !ok || w.Notice.Text != "Imported" || w.Input.Value() != "hello\n世界\n" {
		t.Fatal("failed to restore share", w.Status)
	}
	for _, payload := range []string{"v2.unknown", "v1.bad!", "v1." + strings.Repeat("A", 2<<20)} {
		ok, _ := w.ImportShare(w.ShareBaseURL + "#session=" + payload)
		if !ok || w.Input.Value() != "hello\n世界\n" {
			t.Fatal("invalid link changed input")
		}
	}
}

func TestConfiguredOutputLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	p, err := profile.New(bytes.Replace(text.Definition, []byte("max-outputs: 6"), []byte("max-outputs: 8"), 1), profile.Services{})
	if err != nil {
		t.Fatal(err)
	}
	w, err := p.Open(p.NewInput(), profile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.StopPanes()
	w.Menu = "count"
	if len(w.MenuChoices()) != 8 {
		t.Fatal(w.MenuChoices())
	}
	w.Choice = 7
	w.SelectMenu()
	data, err := w.Bindings.EncodeSession()
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Bindings.LoadSession(data); err != nil || w.Settings.Count != 8 {
		t.Fatal(w.Settings.Count, err)
	}
	w.PanePending = true
	w.Handle(event.Key{Code: '8', Text: "8"})
	if w.Focus.Slot != 7 || w.Focus.Kind != "output" {
		t.Fatal(w.Focus)
	}
	smaller, err := text.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = smaller.ShareInput(data, false, "https://example.org"); err == nil {
		t.Fatal("accepted eight outputs in six-pane profile")
	}
}

func TestFileBackedPluginSnapshot(t *testing.T) {
	w := fixture(t)
	const session = "layout: rows\ninput: test\noutputs:\n  1: {format: plain, plugins: plugin.yaml}\n  2: {format: upper, prefix: keep}\n"
	if err := w.Bindings.LoadSession([]byte(session)); err != nil {
		t.Fatal(err)
	}
	save := func(content string) {
		t.Helper()
		if err := os.WriteFile("plugin.yaml", []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	save("decorate: {style: quotes}")
	check := func(slot int, want string) {
		t.Helper()
		args, err := w.Bindings.PaneArgs(slot)
		if err != nil {
			t.Fatal(err)
		}
		got, err := text.Process("test", args)
		if err != nil || got != want {
			t.Fatalf("output %d %q, want %q (%v)", slot, got, want, err)
		}
	}
	check(0, `"test"`)
	w.OpenSide("output")
	w.Panes[0].SelectedControl = w.OutputPanel(false).FieldID("copy", 0)
	w.ActivateSide()
	w.Transfer.Scope = w.Definition.TransferCategories()[2].Scope
	w.Transfer.Destinations[1] = true
	w.SubmitTransfer()
	if w.Transfer != nil {
		t.Fatal(w.Transfer.Error)
	}
	check(1, `keep"TEST"`)
	save("decorate: {style: brackets}")
	check(0, "[test]")
	check(1, `keep"TEST"`)
	w.SetHost(&tui.BrowserHost{})
	if _, err := w.Bindings.PaneArgs(0); err == nil {
		t.Fatal("file reference resolved in browser")
	}
	check(1, `keep"TEST"`)
}

func TestNamedSessionAndPersonalTemplate(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	p, err := text.Profile()
	if err != nil {
		t.Fatal(err)
	}
	p.SessionTemplate = "template.yaml"
	const initial = "layout: rows\nlive: false\ninput: from template\noutputs: {1: {format: upper, output: cached}}\n"
	template := filepath.Join(home, p.SessionTemplate)
	if err = os.WriteFile(template, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := p.Open(p.NewInput(), profile.Options{UseHomeTemplate: true})
	if err != nil {
		t.Fatal(err)
	}
	if w.Input.Value() != "from template" || w.Panes[0].Raw != "cached" {
		t.Fatal("template and cached output were not restored")
	}
	w.Input.SetValue("local")
	if err = w.SaveSession(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(template)
	if err != nil || string(saved) != initial {
		t.Fatal("local save changed home template")
	}
	w, err = p.Open(p.NewInput(), profile.Options{UseHomeTemplate: true})
	if err != nil || w.Input.Value() != "local" {
		t.Fatal("local session precedence", err)
	}
	if err = os.WriteFile("named.yaml", []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err = p.Open(p.NewInput(), profile.Options{Session: "named.yaml", DefaultInput: true})
	if err != nil || w.Input.Value() != p.Input || w.Panes[0].Raw != "" || w.Settings.Live {
		t.Fatal("fresh input should keep named session options", err)
	}
}

func TestOutputHeaderControls(t *testing.T) {
	w := fixture(t)
	w.Settings.Count = 3
	w.Settings.Live = false
	w.SyncSession()
	for i, value := range []string{"A", "B", "C"} {
		w.Bindings.Result(tui.Result{Slot: i, Text: value})
		w.Panes[i].SetContent(value)
	}
	action := func(slot int, key string, want string, focus int) {
		t.Helper()
		w.SetFocus(tui.Focus{Kind: key, Slot: slot})
		w.Handle(event.Key{Code: event.KeyEnter})
		var out string
		for i := range w.Settings.Count {
			out += w.Bindings.OutputText(i)
		}
		if out != want || w.Active != focus {
			t.Fatalf("action %s: outputs %q, focus %d", key, out, w.Active)
		}
	}
	action(0, "<", "CBA", 2)
	action(2, ">", "ABC", 0)
	action(1, "+", "ABBC", 2)
	w.Bindings.Result(tui.Result{Slot: 2, Text: "D"})
	action(1, "X", "ADC", 1)
	action(2, "X", "AD", 1)
	action(0, "X", "D", 0)
	if strings.Contains(w.Screen().Content, "< >") {
		t.Fatal("unexpected move controls")
	}
}

func TestMultiOutputEditRollsBackOnFailure(t *testing.T) {
	w := fixture(t)
	w.Settings.Count = 2
	before, err := w.Bindings.EncodeSession()
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("injected failure")
	apply := func(o profile.Output) (profile.Output, error) {
		o.Format = "reverse"
		return o, nil
	}
	calls := 0
	cmd, err := w.UpdateOutputs([]int{0, 1}, func(o profile.Output) (profile.Output, error) {
		calls++
		if calls == 2 {
			return o, failure
		}
		return apply(o)
	})
	if cmd != nil || !errors.Is(err, failure) || err.Error() != "OUTPUT-2: injected failure" {
		t.Fatalf("unexpected edit failure: %v", err)
	}
	encode := w.Bindings.EncodeSession
	w.Bindings.EncodeSession = func() ([]byte, error) { return nil, failure }
	cmd, err = w.UpdateOutputs([]int{0, 1}, apply)
	if cmd != nil || !errors.Is(err, failure) {
		t.Fatalf("unexpected save failure: %v", err)
	}
	after, err := encode()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed edit changed session", err)
	}
}

func TestInitialSessionReadFailures(t *testing.T) {
	w := fixture(t)
	w.Definition.SessionFile = "local.yaml"
	w.Definition.SessionTemplate = "template.yaml"
	bad := errors.New("invalid session")
	decode := func([]byte) error { return bad }
	if err := w.ReadInitialSession("", true, decode); err != nil || w.Invalid != "" {
		t.Fatalf("missing default: %v, %q", err, w.Invalid)
	}
	if err := w.ReadInitialSession("named.yaml", true, decode); !errors.Is(err, os.ErrNotExist) || w.Invalid == "" {
		t.Fatalf("missing named session: %v, %q", err, w.Invalid)
	}
	template := filepath.Join(os.Getenv("HOME"), w.Definition.SessionTemplate)
	if err := os.WriteFile(template, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := w.ReadInitialSession("", true, decode)
	if !errors.Is(err, bad) || !strings.Contains(err.Error(), template) || w.Invalid != bad.Error() {
		t.Fatalf("invalid template: %v, %q", err, w.Invalid)
	}
	if err := os.WriteFile("local.yaml", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.ReadInitialSession("", true, decode); err != nil || w.Invalid != bad.Error() {
		t.Fatalf("invalid local session: %v, %q", err, w.Invalid)
	}
}

func TestDiscardAndPreviewSaveFailure(t *testing.T) {
	w := fixture(t)
	w.Discard = true
	w.Invalid = "malformed session"
	w.Bindings.Save = func() error {
		if w.Invalid != "" {
			t.Fatal("discard attempted to save an invalid session")
		}
		return errors.New("save failed")
	}
	if cmd := w.DiscardEdit(); cmd != nil || !w.Discard || w.Invalid != "save failed" {
		t.Fatalf("discard failure: discard=%t invalid=%q", w.Discard, w.Invalid)
	}
	w.Invalid = ""
	w.Bindings.PaneArgs = func(int) ([]string, error) {
		t.Fatal("preview continued after failed save")
		return nil, nil
	}
	if cmd := w.ShowCLICommand(); cmd != nil || w.Modal != "" || w.Status != "save failed" {
		t.Fatalf("preview failure: modal=%q status=%q", w.Modal, w.Status)
	}
}
