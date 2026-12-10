// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/climit-cc/climit/textarea"
	"github.com/glojurelang/glojure/pkg/lang"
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

var runAllOutputs = ys.Function("climit.lifecycle", "run-all")
var startLiveOutputs = ys.Function("climit.lifecycle", "start-live")
var saveSession = ys.Function("climit.lifecycle", "save-session")

func (w *Workspace) reportError(err error) { w.Status = err.Error() }

func (w *Workspace) RunAllWithNotice(notice string) Command {
	w.Revision++
	cmd, _ := runAllOutputs(w.saveSettings, w.reportError,
		func() int { return w.Settings.Count }, w.RunPane, notice, w.Notice.Show, Batch).(Command)
	return cmd
}

func (w *Workspace) StartLive() Command {
	w.Input.GotoTop()
	return startLiveOutputs(w.Settings.Live, w.Invalid, Command(textarea.Blink),
		w.RunAll, Batch).(Command)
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

var inputChanged = ys.Function("climit.lifecycle", "input-changed")
var discardEdit = ys.Function("climit.lifecycle", "discard-edit")

func (w *Workspace) InputChanged() Command {
	return inputChanged(w.Settings.Count, w.StopPanes, func(status string) int {
		w.Revision++
		w.Status = status
		return w.Revision
	}, func(slot int, status string) { w.Panes[slot].Status = status },
		func(ms, revision int) Command {
			return After(time.Duration(ms)*time.Millisecond, func(time.Time) any {
				return InputRevision(revision)
			})
		}).(Command)
}

func (w *Workspace) invalidate(err error) { w.Invalid = err.Error() }

func (w *Workspace) DiscardEdit() Command {
	cmd, _ := discardEdit(func() { w.Invalid = "" }, w.invalidate, w.saveSettings,
		func() { w.Discard = false }, w.RunAll).(Command)
	return cmd
}

func (w *Workspace) SaveSession() error {
	var encode any
	if w.Bindings.EncodeSession != nil {
		encode = w.Bindings.EncodeSession
	}
	store := func(data []byte) error { return SaveFile(w.SessionPath, data) }
	if w.Host != nil {
		store = w.Host.Save
	}
	err, _ := saveSession(w.Editing, w.Invalid, encode, store, w.Host != nil, w.reportError).(error)
	return err
}

// ReadInitialSession loads the selected session. A missing default file is
// normal on first use. Invalid local sessions stay available for repair.
func (w *Workspace) ReadInitialSession(path string, useTemplate bool, decode func([]byte) error) error {
	w.SessionPath = cmp.Or(path, w.Definition.SessionFile)
	read := os.ReadFile
	if w.Host != nil {
		read = func(string) ([]byte, error) { return w.Host.Load() }
	}
	files := lang.NewVector(func(path string) bool {
		_, err := os.Stat(path)
		return os.IsNotExist(err)
	}, func() any {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		return filepath.Join(home, w.Definition.SessionTemplate)
	}, os.IsNotExist, func(source string, err error) error {
		return fmt.Errorf("%s: %w", source, err)
	})
	err, _ := loadSession(path, w.SessionPath, useTemplate, files, read, decode, w.invalidate).(error)
	return err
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
	args, err := w.Bindings.PaneArgs(slot)
	if err != nil {
		return p.Run(slot, func(context.Context) string { return "Errors:\n" + err.Error() })
	}
	runner := w.runner
	if w.Host != nil && w.Host.Run != nil {
		runner = w.Host.Run
	}
	input := w.Input.Value()
	flag := w.Definition.Command.WidthFlag
	if flag == "" {
		return p.RunCLI(slot, input, args, runner)
	}
	return (paneRun{slot: slot, input: input, args: args, runner: runner}).atWidth(p, flag, p.contentWidth())
}

var showCommand = ys.Function("climit.commands", "show-command")

func (w *Workspace) ShowCLICommand() Command {
	preview := func(binary, cwd string, args []string, slot int) (string, error) {
		if flag := w.Definition.Command.WidthFlag; flag != "" {
			args = append([]string{flag, strconv.Itoa(w.Panes[slot].contentWidth())}, args...)
		}
		return w.Definition.PreviewCommand(binary, cwd, args, w.Input.Value())
	}
	present := func(title, command string) Command {
		w.ModalTitle, w.Modal = title, command
		return w.CopyText(CopyCommand, command, w.ClipboardWriter())
	}
	cmd, _ := showCommand(w.Definition.Title, w.Host != nil, w.saveSettings, w.reportError,
		lang.NewVector(os.Executable, os.Getwd),
		lang.NewVector(func() int { return w.Active }, w.Bindings.PaneArgs, preview), present).(Command)
	return cmd
}

var loadSession = ys.Function("climit.lifecycle", "load-session")
var resumeOutputs = ys.Function("climit.lifecycle", "resume")

// ResumeSession restores cached output and schedules runs made necessary by
// edits to the input, output settings or live mode.
func (w *Workspace) ResumeSession(before WorkspaceSettings, inputChanged bool, changed func(int) bool) Command {
	var cmds []Command
	resumeOutputs(w.Settings.Count, len(w.Panes), before.Count, w.Settings.Live, before.Live,
		inputChanged, lang.NewFnFunc1(func(i any) any { return w.ResumeRuns[ys.Int(i)] }), lang.NewVector(
			ys.IndexAction(func(i int) { w.Panes[i].SetContent(w.Bindings.OutputText(i)) }),
			lang.NewFnFunc1(func(i any) any { return changed(ys.Int(i)) }),
			ys.IndexAction(func(i int) {
				cmds = append(cmds, w.RunPane(i))
				w.ResumeRuns[i] = false
			}),
			ys.IndexAction(func(i int) { w.Panes[i].Stop() }),
		))
	return Batch(cmds...)
}
