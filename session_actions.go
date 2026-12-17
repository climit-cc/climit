// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/climit-cc/climit/textarea"
)

type InputRevision int

func (w *Workspace) saveSettings() error {
	if w.Bindings.Save != nil {
		return w.Bindings.Save()
	}
	return w.SaveSession()
}

func (w *Workspace) RunAll() Command {
	return w.RunAllWithNotice("")
}

func (w *Workspace) RunAllWithNotice(notice string) Command {
	w.Revision++
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
		return nil
	}
	var cmds []Command
	for i := 0; i < w.Settings.Count; i++ {
		cmds = append(cmds, w.RunPane(i))
	}
	if notice != "" {
		cmds = append(cmds, w.Notice.Show(notice))
	}
	return Batch(cmds...)
}

func (w *Workspace) StartLive() Command {
	w.Input.GotoTop()
	if w.Invalid != "" || !w.Settings.Live {
		return textarea.Blink
	}
	return Batch(textarea.Blink, w.RunAll())
}

func (w *Workspace) StopPanes() {
	for i := range w.Panes {
		w.Panes[i].Stop()
	}
}

func (w *Workspace) changed() Command {
	if w.Bindings.Changed != nil {
		return w.Bindings.Changed()
	}
	return w.InputChanged()
}

func (w *Workspace) InputChanged() Command {
	w.StopPanes()
	w.Revision++
	w.Status = "Edited; output stale"
	for i := 0; i < w.Settings.Count; i++ {
		w.Panes[i].Status = "Stale"
	}
	revision := w.Revision
	return After(300*time.Millisecond, func(time.Time) any { return InputRevision(revision) })
}

func (w *Workspace) DiscardEdit() Command {
	w.Invalid = ""
	if err := w.saveSettings(); err != nil {
		w.Invalid = err.Error()
		return nil
	}
	w.Invalid = ""
	w.Discard = false
	return w.RunAll()
}

func (w *Workspace) SaveSession() error {
	if w.Bindings.EncodeSession == nil || w.Editing || w.Invalid != "" {
		return nil
	}
	data, err := w.Bindings.EncodeSession()
	if err != nil {
		return err
	}
	if w.Host != nil {
		if err := w.Host.Save(data); err != nil {
			w.Status = err.Error()
		}
		return nil
	}
	return SaveFile(w.SessionPath, data)
}

// ReadInitialSession loads the selected session. A missing default file is
// normal on first use. Invalid local sessions stay available for repair.
func (w *Workspace) ReadInitialSession(path string, useTemplate bool, decode func([]byte) error) error {
	w.SessionPath = w.Definition.SessionFile
	explicit := path != ""
	if explicit {
		w.SessionPath = path
	}
	source := w.SessionPath
	if !explicit && useTemplate {
		if _, err := os.Stat(source); os.IsNotExist(err) {
			if home, err := os.UserHomeDir(); err == nil {
				candidate := filepath.Join(home, w.Definition.SessionTemplate)
				if _, err := os.Stat(candidate); err == nil || !os.IsNotExist(err) {
					source = candidate
				}
			}
		}
	}
	read := os.ReadFile
	if w.Host != nil {
		read = func(string) ([]byte, error) { return w.Host.Load() }
	}
	data, err := read(source)
	if err != nil {
		if !explicit && source == w.SessionPath && os.IsNotExist(err) {
			return nil
		}
		w.Invalid = err.Error()
		return err
	}
	if err := decode(data); err != nil {
		w.Invalid = err.Error()
		if source != w.SessionPath {
			return fmt.Errorf("%s: %w", source, err)
		}
	}
	return nil
}

// paneRun retains the input and options that produced this output. Resizing a
// stale pane in manual-run mode must not compile the user's unsubmitted edits.
type paneRun struct {
	slot, width int
	input       string
	args        []string
	runner      Runner
}

func (run paneRun) atWidth(p *Pane, flag string, width int) Command {
	run.width = width
	args := append([]string{flag, strconv.Itoa(width)}, run.args...)
	cmd := p.RunCLI(run.slot, run.input, args, run.runner)
	p.pending = &run
	return cmd
}

// RunPane takes a snapshot of the pane arguments and input before scheduling.
func (w *Workspace) RunPane(slot int) Command {
	p := &w.Panes[slot]
	var args []string
	var request PaneRequest
	var err error
	typed := w.Host != nil && w.Host.RunPane != nil && w.Bindings.PaneRequest != nil
	if typed {
		request, err = w.Bindings.PaneRequest(slot)
		args = request.Args
	} else {
		args, err = w.Bindings.PaneArgs(slot)
	}
	if err != nil {
		return p.Run(slot, func(context.Context) string { return "Errors:\n" + err.Error() })
	}
	runner := w.runner
	if w.Host != nil && w.Host.Run != nil {
		runner = w.Host.Run
	}
	input := w.Input.Value()
	flag := w.Definition.Command.WidthFlag
	if typed {
		run := w.Host.RunPane
		prefix, suffix := w.Definition.Command.BrowserPrefix, w.Definition.Command.BrowserSuffix
		runner = func(ctx context.Context, slot int, input string, args []string) (string, error) {
			next := request
			next.Input = input
			if flag != "" {
				next.Width, _ = strconv.Atoi(args[1])
			}
			next.Args = append([]string{}, prefix...)
			next.Args = append(next.Args, args...)
			next.Args = append(next.Args, suffix...)
			return run(ctx, slot, next)
		}
	}
	if flag == "" {
		return p.RunCLI(slot, input, args, runner)
	}
	return (paneRun{slot: slot, input: input, args: args, runner: runner}).atWidth(p, flag, p.contentWidth())
}

func (w *Workspace) ShowCLICommand() Command {
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
		return nil
	}
	binary, cwd := w.Definition.Title, "."
	if w.Host == nil {
		var err error
		if binary, err = os.Executable(); err != nil {
			w.Status = err.Error()
			return nil
		}
		if cwd, err = os.Getwd(); err != nil {
			w.Status = err.Error()
			return nil
		}
	}
	args, err := w.Bindings.PaneArgs(w.Active)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	if flag := w.Definition.Command.WidthFlag; flag != "" {
		args = append([]string{flag, strconv.Itoa(w.Panes[w.Active].contentWidth())}, args...)
	}
	command, err := w.previewInputCommand(binary, cwd, args)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	w.Modal = command
	w.ModalTitle = fmt.Sprintf("Run OUTPUT-%d as CLI. Copying command...", w.Active+1)
	return w.CopyText(CopyCommand, command, w.ClipboardWriter())
}

func (w *Workspace) previewInputCommand(binary, cwd string, args []string) (string, error) {
	if w.openedText.path == "" {
		return w.Definition.PreviewCommand(binary, cwd, args, w.Input.Value())
	}
	definition := *w.Definition
	path := w.openedText.path
	if strings.HasPrefix(path, "-") {
		path = "./" + path
	}
	definition.Command.InputFile = path
	return definition.PreviewCommand(binary, cwd, args)
}

// ResumeSession restores cached output and schedules runs made necessary by
// edits to the input, output settings or live mode.
func (w *Workspace) ResumeSession(before WorkspaceSettings, inputChanged bool, changed func(int) bool) Command {
	var cmds []Command
	for i := range w.Settings.Count {
		w.Panes[i].SetContent(w.Bindings.OutputText(i))
		if w.ResumeRuns[i] || (w.Settings.Live && (inputChanged || !before.Live)) || i >= before.Count || changed(i) {
			cmds = append(cmds, w.RunPane(i))
			w.ResumeRuns[i] = false
		}
	}
	for i := w.Settings.Count; i < len(w.Panes); i++ {
		w.Panes[i].Stop()
	}
	return Batch(cmds...)
}
