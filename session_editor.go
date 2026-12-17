// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type EditorResult struct {
	Config      bool
	Err         error
	DiscardPath string
}

func (w *Workspace) SetHost(host *BrowserHost) {
	w.Host = host
	w.Browser = host != nil
	w.Orientation = nil
	w.InputArea = nil
	w.RepositoryLink = nil
	w.inputIcons = autoInputIcons
	w.saveInputIcons = nil
	if host != nil {
		w.Orientation = host.PhoneOrientation
		w.InputArea = host.InputArea
		w.RepositoryLink = host.RepositoryLink
		if host.LoadInputIcons != nil {
			w.loadInputIcons(host.LoadInputIcons())
		}
		w.saveInputIcons = host.SaveInputIcons
	}
}

func (w *Workspace) EditSettings() Command {
	if w.Host != nil {
		data, err := w.Bindings.EncodeSession()
		if err != nil {
			w.Status = err.Error()
			return nil
		}
		return w.BrowserEdit("settings", string(data), false)
	}
	w.Editing = true
	for i := 0; i < w.Settings.Count; i++ {
		if w.Panes[i].Status == "Running" {
			w.ResumeRuns[i] = true
		}
	}
	w.StopPanes()
	line := 1
	if w.Sidebar == "output" {
		if data, err := os.ReadFile(w.SessionPath); err == nil {
			prefix := fmt.Sprintf("  %d:", w.Active+1)
			for i, text := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(text, prefix) {
					line = i + 1
					break
				}
			}
		}
	}
	return RunProcess(exec.Command("vim", fmt.Sprintf("+%d", line), w.SessionPath), func(err error) any { return EditorResult{Config: true, Err: err} })
}

func (w *Workspace) EditFocused() Command {
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
		return nil
	}
	if w.Focus.Kind == "side" && w.Sidebar == "help" {
		return w.editSnapshot(w.Definition.Title+"-help-*.txt", strings.Join(w.Bindings.SideRows(), "\n")+"\n")
	}
	if w.Focus.Kind == "side" && w.Sidebar != "help" {
		return w.EditSettings()
	}
	if w.Focus.Kind == "output" || w.Focus.Kind == "format" || w.Focus.Kind == "pane-config" {
		return w.editOutput()
	}
	if w.Focus.Kind == "input" {
		return w.editInput()
	}
	return nil
}

func (w *Workspace) editOutput() Command {
	text := w.Panes[w.Active].Raw
	if w.Bindings.OutputText != nil {
		text = w.Bindings.OutputText(w.Active)
	}
	return w.editSnapshot(w.Definition.Title+"-output-*."+w.Definition.Site.Language, text)
}

func (w *Workspace) editSnapshot(pattern, text string) Command {
	if w.Host != nil {
		return w.BrowserEdit("preview", text, true)
	}
	path, err := EditorFile(pattern, text)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	w.EditorPath = path
	return EditFile(path, func(err error) any { return EditorResult{Err: err, DiscardPath: path} })
}

func (w *Workspace) editInput() Command {
	if w.Host != nil {
		return w.BrowserEdit("input", w.Input.Value(), false)
	}
	path, err := EditorFile(w.Definition.Title+"-input-*."+w.Definition.Site.Language, w.Input.Value())
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	w.EditorPath = path
	w.inputEditorPosition = w.Input.CursorPosition()
	done := func(err error) any { return EditorResult{Err: err} }
	return editFileAtLine(path, w.inputEditorPosition.Row+1, done)
}

func (w *Workspace) finishEditor(v EditorResult) Command {
	if v.DiscardPath != "" {
		os.Remove(v.DiscardPath)
		if v.Err != nil {
			w.Status = v.Err.Error()
		}
		return nil
	}
	if v.Config {
		w.Editing = false
		if v.Err != nil {
			w.Invalid = v.Err.Error()
			return nil
		}
		data, err := os.ReadFile(w.SessionPath)
		if err != nil {
			w.Invalid = err.Error()
			return nil
		}
		return w.Bindings.ReloadSession(data)
	}
	defer os.Remove(w.EditorPath)
	if v.Err != nil {
		w.Status = v.Err.Error()
		return nil
	}
	data, err := os.ReadFile(w.EditorPath)
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	if string(data) == w.Input.Value() {
		return nil
	}
	w.applyInputEditorText(string(data))
	return w.InputChanged()
}

func (w *Workspace) applyInputEditorText(text string) {
	if text != w.Input.Value() {
		w.Input.SetValue(text)
		w.Input.SetCursorPosition(w.inputEditorPosition)
	}
}

// EditField opens a text prompt and calls apply when the user accepts it.
func (w *Workspace) EditField(title, hint, value string, apply func(string) Command) Command {
	field := NewFieldInput()
	field.SetWidth(45)
	field.SetValue(value)
	field.Focus()
	w.Field = &field
	w.applyField = apply
	w.ModalTitle, w.Modal = title, hint
	return FieldBlink
}

// ConfigFileEditor keeps the original contents until an edit is accepted.
type ConfigFileEditor struct {
	Path, Failure string
	Temporary     bool
	title         string
	backup        []byte
	apply         func([]byte) (Command, error)
}

type ConfigFileResult struct{ Err error }

// EditConfigFile edits a referenced file in place or creates a temporary
// document for inline settings.
func (w *Workspace) EditConfigFile(title, path, text string, apply func([]byte) (Command, error)) Command {
	edit := ConfigFileEditor{title: title, Temporary: path == "", apply: apply}
	var err error
	if edit.Temporary {
		edit.Path, err = EditorFile(w.Definition.Title+"-settings-*."+w.Definition.Site.Language, text)
	} else {
		edit.Path = w.SessionRelativePath(path)
		edit.backup, err = os.ReadFile(edit.Path)
	}
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	w.ConfigEdit = edit
	return w.openConfigFile()
}

func (w *Workspace) openConfigFile() Command {
	w.Editing = true
	w.ConfigEdit.Failure, w.Modal = "", ""
	return EditFile(w.ConfigEdit.Path, func(err error) any { return ConfigFileResult{Err: err} })
}

func (w *Workspace) closeConfigFile() {
	if w.ConfigEdit.Temporary {
		os.Remove(w.ConfigEdit.Path)
	}
	w.ConfigEdit = ConfigFileEditor{}
	w.Editing, w.Modal = false, ""
}

func (w *Workspace) finishConfigFile(err error) Command {
	if w.ConfigEdit.apply == nil {
		return nil
	}
	var data []byte
	var cmd Command
	if err == nil {
		data, err = os.ReadFile(w.ConfigEdit.Path)
	}
	if err == nil {
		cmd, err = w.ConfigEdit.apply(data)
	}
	if err != nil {
		w.ConfigEdit.Failure = err.Error()
		w.ModalTitle = "Invalid " + w.ConfigEdit.title
		w.Modal = err.Error() + "\n\nR: re-edit  D: discard"
		return nil
	}
	w.closeConfigFile()
	if err := w.saveSettings(); err != nil {
		w.Status = err.Error()
	}
	return cmd
}

func (w *Workspace) configFileKey(key string) Command {
	switch key {
	case "r", w.Definition.Shortcuts["paneedit"]:
		return w.openConfigFile()
	case "d":
		if !w.ConfigEdit.Temporary {
			if err := os.WriteFile(w.ConfigEdit.Path, w.ConfigEdit.backup, 0o600); err != nil {
				w.Status = err.Error()
				return nil
			}
		}
		w.closeConfigFile()
	}
	return nil
}
