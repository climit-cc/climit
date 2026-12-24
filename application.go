// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

// Package climit builds terminal and browser workspaces from YAML definitions.
package climit

import (
	"bytes"
	"context"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/textarea"
)

// Runner processes one input. Browser applications can supply a Wasm worker.
type Runner func(ctx context.Context, slot int, input string, args []string) (string, error)

// SetRunner supplies the processor for subsequently scheduled pane runs.
func (w *Workspace) SetRunner(runner Runner) { w.runner = runner }

// RunCLI captures input and arguments before starting cancellable background work.
// A nil runner invokes the current executable with the configured arguments.
func (p *Pane) RunCLI(slot int, input string, args []string, runner Runner) Command {
	if runner == nil {
		runner = runExecutable
	}
	return p.Run(slot, func(ctx context.Context) string {
		text, err := runner(ctx, slot, input, args)
		if err != nil {
			text += "\nErrors:\n" + err.Error()
		}
		return text
	})
}

func runExecutable(ctx context.Context, _ int, input string, args []string) (string, error) {
	binary, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdin = strings.NewReader(input)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err = cmd.Run()
	if stderr.Len() > 0 {
		return out.String() + "\nErrors:\n" + stderr.String(), nil
	}
	return out.String(), err
}

// New loads an embedded definition. Each pane runs the existing CLI with the
// selected format's flag and args. Supply a Runner for in-process processing.
func New(data []byte, runner Runner) (*Workspace, error) {
	d, err := DecodeDefinition(data)
	if err != nil {
		return nil, err
	}
	return d.NewApplication(runner), nil
}

// NewApplication constructs a runnable workspace from a validated definition.
func (d Definition) NewApplication(runner Runner) *Workspace {
	if len(d.Layouts) == 0 {
		d.Layouts = []string{d.Layout}
	}
	d.Panels = maps.Clone(d.Panels)
	if d.Panels == nil {
		d.Panels = map[string][]PanelItem{}
	}
	if len(d.Panels["global"]) == 0 {
		d.Panels["global"] = []PanelItem{{Field: "layout", Label: "Layout"}}
	}
	fields := d.Panels["output"]
	var prefix []PanelItem
	if !slices.ContainsFunc(fields, func(f PanelItem) bool { return f.Field == "format" }) {
		prefix = append(prefix, PanelItem{Field: "format", Label: "Format"})
	}
	if len(d.Options) > 0 && !slices.ContainsFunc(fields, func(f PanelItem) bool { return f.Kind == "toggles" }) {
		prefix = append(prefix, PanelItem{Field: "options", Kind: "toggles"})
	}
	d.Panels["output"] = append(prefix, fields...)
	type output struct {
		format string
		fields FieldValues
		text   *string
	}
	defaultOutput := func() output { return output{format: d.Outputs[0]} }
	fresh := func() SessionDocument[output] {
		doc := SessionDocument[output]{WorkspaceSettings: d.Defaults(), Input: d.Input, Outputs: map[int]output{}}
		for i, id := range d.Outputs {
			doc.Outputs[i+1] = output{format: id}
		}
		return doc
	}
	doc := fresh()
	app := NewSessionApplication(&d, d.NewInput(), &doc, SessionAdapter[SessionDocument[output], output]{
		Document:      func(s *SessionDocument[output]) *SessionDocument[output] { return s },
		Format:        func(o *output) *string { return &o.format },
		Text:          func(o *output) **string { return &o.text },
		Fields:        func(o *output) *FieldValues { return &o.fields },
		EqualSettings: func(a, b output) bool { return a.format == b.format && maps.Equal(a.fields, b.fields) },
		DefaultOutput: defaultOutput,
		CloneSettings: func(o output) output { o.fields = maps.Clone(o.fields); return o },
	})
	app.runner = runner
	app.Bindings.PaneArgs = func(slot int) ([]string, error) {
		f := d.Formats[app.Bindings.Format(slot)]
		args := slices.Clone(f.Args)
		if f.Flag != "" {
			args = append([]string{f.Flag}, args...)
		}
		fields := doc.Outputs[slot+1].fields
		for _, flag := range d.Options {
			if value, ok := fields[flag].(bool); ok {
				args = append(args, d.ToggleArguments(flag, value)...)
			}
		}
		extra, err := d.FieldArguments(fields)
		return append(args, extra...), err
	}
	app.Bindings.Changed = func() Command {
		if doc.Live {
			return app.RunAll()
		}
		return nil
	}
	app.BindSessionPanel(PanelExtensions{Reset: func() Command {
		app.StopPanes()
		app.apply(fresh())
		return app.RunAllWithNotice("Session reset")
	}})
	return app.Workspace
}

// Run adds a terminal UI to a CLI using only its embedded definition.
func Run(data []byte) error {
	w, err := New(data, nil)
	if err != nil {
		return err
	}
	return RunTerminal(w)
}

func (w *Workspace) Init() Command {
	if w.Bindings.EncodeSession != nil {
		return w.StartLive()
	}
	return w.action("run")
}

func (w *Workspace) Handle(msg any) Command {
	if w.about != nil {
		if cmd, handled := w.handleAbout(msg); handled {
			return cmd
		}
	}
	switch v := msg.(type) {
	case event.Pointer:
		if action := w.heldHistory.action; action != "" {
			hit, enabled := w.inputActionAt(v.X, v.Y)
			if v.Kind != event.Motion || v.Button != event.Left || !enabled || hit != action {
				w.heldHistory.action = ""
			}
		}
		if v.Kind == event.Motion {
			if w.textFile != nil && w.Settings.Mouse && v.Button == event.NoButton {
				id, enabled := w.textFileButtonAt(v, w.textFileInterior())
				return w.setHover(Focus{Kind: "text-file-button", Slot: id}, enabled, "")
			}
			if w.Menu == "main" && w.Settings.Mouse && v.Button == event.NoButton {
				menu := w.mainMenuView()
				if i, ok := menu.Hit(v.X, v.Y); ok {
					enabled := i >= len(menu.Disabled) || !menu.Disabled[i]
					return w.setHover(Focus{Kind: "task-menu-item", Slot: i}, enabled, menu.Choices[i])
				}
			}
			target, enabled := w.hoverAction(v)
			return w.setHover(target, enabled, w.buttonTip(target))
		}
		w.setHover(Focus{}, false, "")
	case event.Key, event.Paste, event.Size, event.Resume, event.Blur, BrowserAction:
		w.setHover(Focus{}, false, "")
		w.heldHistory.action = ""
	}
	if k, ok := msg.(event.Key); ok && w.Definition != nil && slices.Contains(w.Definition.IgnoredKeys, k.String()) {
		return nil
	}
	cmd := w.handleEvent(msg)
	if w.Definition == nil || w.Definition.Command.WidthFlag == "" {
		return cmd
	}
	// Resolve geometry after the action: focus, overlays and maximize can
	// change the visible widths without a terminal resize event.
	w.arrange()
	for i := range w.Settings.Count {
		p := &w.Panes[i]
		run := p.pending
		if run == nil {
			run = p.displayed
		}
		if run != nil && p.Rect.W > 0 && p.contentWidth() != run.width && !w.Editing && w.Invalid == "" {
			status := p.Status
			cmd = Batch(cmd, run.atWidth(p, w.Definition.Command.WidthFlag, p.contentWidth()))
			p.Status = status
		}
	}
	return cmd
}

var pasteLineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func (w *Workspace) handleEvent(msg any) Command {
	if result, ok := msg.(textFileResult); ok {
		return w.finishTextFile(result)
	}
	if result, ok := msg.(textPickerResult); ok {
		if w.textFile != nil && w.textFile.picker == result.picker {
			w.finishTextPickerRead(result)
		}
		return nil
	}
	if w.textFile != nil {
		switch v := msg.(type) {
		case event.Key, event.Paste:
			return w.handleTextFile(msg)
		case event.Pointer:
			if w.Settings.Mouse {
				return w.clickTextFile(v)
			}
			return nil
		}
		if event.IsBlink(msg) {
			return w.handleTextFile(msg)
		}
	}

	if d := w.Transfer; d != nil {
		switch v := msg.(type) {
		case event.Pointer:
			if w.Settings.Mouse {
				return d.Mouse(v)
			}
			return nil
		case event.Key, event.Paste:
			return d.Handle(v)
		}
		if event.IsBlink(msg) {
			return d.Handle(msg)
		}
	}
	if cmd, ok := w.HandleFeedback(msg); ok {
		return cmd
	}
	switch v := msg.(type) {
	case Result:
		if w.ApplyResult(v) && w.Bindings.Result != nil {
			w.Bindings.Result(v)
		}
	case ConfigFileResult:
		return w.finishConfigFile(v.Err)
	case EditorResult:
		return w.finishEditor(v)
	case browserEditResult:
		return w.finishBrowserEdit(v)
	case BrowserAction:
		if w.Transfer != nil || w.Host == nil {
			return nil
		}
		return w.browserAction(v)
	case InputRevision:
		if int(v) == w.Revision && w.Invalid == "" && !w.Editing {
			if w.Settings.Live {
				return w.RunAll()
			}
			if err := w.saveSettings(); err != nil {
				w.Status = err.Error()
			}
		}
		return nil
	case TransferResult:
		return w.Transfer.Finish(v)
	case event.Resume:
		return nil
	case event.Size:
		old := min(84, w.Width)
		w.Width, w.Height = v.Width, v.Height
		w.arrange()
		if d := w.Transfer; d != nil && old != min(84, w.Width) && d.Confirm == "" {
			d.Field, d.Column, d.Scroll, d.Error = 0, 0, 0, ""
			return d.MoveFocus(1, true)
		}
	case NoticeTick:
		return w.Notice.Advance(v)
	case hoverTipTick:
		if uint64(v) == w.hoverTip.generation {
			w.hoverTip.ready = true
		}
		return nil
	case historyRepeatTick:
		return w.repeatHistory(v)
	case confirmNoticeTick:
		cmd := w.confirmNotice.Advance(NoticeTick(v))
		if w.confirmNotice.Text == "" {
			w.cancelConfirmation()
		}
		return confirmNoticeCommand(cmd)
	case event.Pointer:
		w.PanePending = false
		if !w.Settings.Mouse {
			return nil
		}
		w.cancelConfirmation()
		if w.Invalid != "" {
			if v.Kind == event.Press && v.Button == event.Left && v.Y == DisplayHeight(ConfigErrorHeading(w.Width, w.Invalid))+1 {
				if v.X < 9 {
					return w.EditSettings()
				}
				if v.X >= 11 && v.X < 20 {
					return w.DiscardEdit()
				}
			}
			return nil
		}
		if w.Modal != "" {
			if v.Kind == event.Press && v.Button == event.Left && DismissPreview(w.Screen().Content, w.Width, v.X, v.Y) {
				return w.Handle(event.Key{Code: event.KeyEscape})
			}
			return nil
		}
		return w.HandlePointer(v)
	case event.Key:
		key := v.String()
		if strings.HasPrefix(w.Modal, "http") && strings.Contains(w.Modal, "#session=v1.") {
			switch key {
			case "up":
				w.Scroll--
				return nil
			case "down":
				w.Scroll++
				return nil
			case "pgup":
				w.Scroll -= max(1, w.Height-4)
				return nil
			case "pgdown":
				w.Scroll += max(1, w.Height-4)
				return nil
			}
		}
		if w.FocusDigit(key) {
			w.cancelConfirmation()
			w.arrange()
			return nil
		}
		if w.Field != nil {
			switch key {
			case "enter", "esc":
				value := w.Field.Value()
				apply := w.applyField
				w.Modal = ""
				w.Field = nil
				w.applyField = nil
				if key == "enter" {
					return apply(value)
				}
				return nil
			}
			return w.Field.Handle(v)
		}
		if w.ConfigEdit.Failure != "" {
			return w.configFileKey(v.String())
		}
		if key != "" && key == w.Definition.Shortcuts["suspend"] {
			if w.Browser {
				return nil
			}
			w.Modal = ""
			w.CancelCopy()
			w.cancelConfirmation()
			return Suspend
		}
		if w.Invalid != "" {
			switch key {
			case "tab", "shift+tab", "left", "right":
				w.Discard = !w.Discard
			case "r", w.Definition.Shortcuts["paneedit"]:
				return w.EditSettings()
			case "d":
				return w.DiscardEdit()
			case "enter", "space":
				if w.Discard {
					return w.DiscardEdit()
				}
				return w.EditSettings()
			}
			return nil
		}
		if w.Modal != "" {
			w.Modal = ""
			w.CancelCopy()
			w.cancelConfirmation()
			return nil
		}
		return w.HandleKey(v)
	case event.Paste:
		w.cancelConfirmation()
		if w.Field != nil {
			return w.Field.Handle(v)
		}
		if w.Focus.Kind == "input" && w.Menu == "" && w.Modal == "" {
			if ok, cmd := w.ImportShare(v.Content); ok {
				return cmd
			}
			// Some terminals send pasted line breaks as carriage returns.
			w.Input.InsertString(pasteLineEndings.Replace(v.Content))
			return w.changed()
		}
	default:
		return w.ReadPane(msg, w.changed)
	}
	return nil
}

func (w *Workspace) Screen() Screen {
	w.arrange()
	prompt, focused := "", false
	if w.Field != nil {
		prompt, focused = w.Field.View(), true
	}
	if w.Host != nil {
		visible := w.Transfer == nil && w.Modal == "" && w.Invalid == "" &&
			w.about == nil && !w.Editing && w.Menu == ""
		switch {
		case w.Host.TaskMenu != nil:
			w.Host.TaskMenu(w.menuColumn(), visible, w.textFileDirty(), w.WorkspaceFocus != "output", w.taskMenuItems())
		case w.Host.TextMenu != nil:
			w.Host.TextMenu(w.menuColumn(), visible, w.textFileDirty(), w.WorkspaceFocus != "output", mainMenuItems[:menuShare])
		}
	}
	if w.RepositoryLink != nil {
		w.RepositoryLink(w.Transfer == nil && w.Modal == "" && w.Invalid == "" && w.about == nil && !w.Editing && w.Menu == "")
	}
	if w.Host != nil && w.Host.Hover != nil {
		w.Host.Hover(w.pointerHovered())
	}
	if w.InputArea != nil {
		r := w.InputRect
		edit := w.Sidebar == "" && w.Menu == "" && w.Modal == "" && w.Transfer == nil && w.about == nil && w.textFile == nil
		if !edit {
			r = Rect{}
		}
		if focused {
			r = Rect{W: w.Width, H: w.Height}
		}
		w.InputArea(r.X+1, r.Y+2, max(0, r.W-2), max(0, r.H-3), w.Focus.Kind == "input" && edit)
	}
	var content string
	switch {
	case w.Invalid != "":
		content = ConfigErrorView(w.Width, w.Invalid, w.Discard)
	case w.about != nil:
		content = w.renderAbout()
	case w.Modal != "":
		content = w.Preview(w.ModalTitle, w.Modal, prompt, w.ConfigEdit.Failure != "")
	default:
		view := w.WorkspaceView()
		if w.textFile != nil {
			view.Overlay = w.textFileView()
		}
		if w.Transfer != nil {
			r, box := w.Transfer.View()
			view.Overlay = &Overlay{Rect: r, Body: box}
		}
		content = view.Render()
	}
	return Screen{Content: content, Mouse: w.Settings.Mouse}
}

// WorkspaceView composes the panes, sidebar and active menu before overlays.
func (w *Workspace) WorkspaceView() WorkspaceView {
	view := w.View(func(slot int) string { return w.Definition.Formats[w.Bindings.Format(slot)].Label })
	if w.Sidebar != "" {
		selected := w.GlobalRow
		if w.Bindings.SideSelection != nil {
			selected = w.Bindings.SideSelection()
		}
		view.Side = SidebarView{Rect: w.SideRect, Kind: w.Sidebar, Selected: selected, Rows: w.Bindings.SideRows(), Scroll: &w.Scroll, Manual: w.ManualScroll}
	}
	if w.Menu == "main" {
		menu := w.mainMenuView()
		view.Menu = &menu
	} else if w.Menu != "" {
		menu := w.Bindings.MenuView()
		view.Menu = &menu
	}
	return view
}

func (d Definition) NewInput() *textarea.Model {
	input := textarea.New()
	input.CharLimit = 0
	input.SetValue(d.Input)
	input.ResetHistory()
	input.Focus()
	return &input
}

// TerminalInput selects the operand, piped data, or the definition's example.
// The boolean reports an explicit input that should take priority over a session.
func (d Definition) TerminalInput(operand string, useDefault bool) (*textarea.Model, bool, error) {
	input, explicit, _, err := d.terminalInput(operand, useDefault)
	return input, explicit, err
}

func (d Definition) terminalInput(operand string, useDefault bool) (*textarea.Model, bool, openedTextFile, error) {
	input := d.NewInput()
	var opened openedTextFile
	if useDefault {
		return input, false, opened, nil
	}
	if operand != "" && operand != "-" {
		data, err := os.ReadFile(operand)
		if err != nil {
			return nil, false, opened, err
		}
		input.SetValue(string(data))
		if info, err := os.Stat(operand); err == nil && info.Mode().IsRegular() {
			opened = openedTextFile{path: operand, baseline: input.Value()}
		}
		return input, true, opened, nil
	}
	stat, err := os.Stdin.Stat()
	if err != nil {
		return nil, false, opened, err
	}
	if stat.Mode()&os.ModeCharDevice == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, false, opened, err
		}
		if len(data) > 0 || operand == "-" {
			input.SetValue(string(data))
			return input, true, opened, nil
		}
	}
	return input, operand != "", opened, nil
}
