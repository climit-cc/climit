// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "context"

// PaneRequest is a snapshot of the input and settings for one browser run.
type PaneRequest struct {
	Input    string                    `json:"input"`
	Format   string                    `json:"format"`
	Fields   FieldValues               `json:"fields,omitempty"`
	Sections map[string]map[string]any `json:"sections,omitempty"`
	Options  []string                  `json:"options,omitempty"`
	Width    int                       `json:"width,omitempty"`
	Args     []string                  `json:"args"`
}

// BrowserHost supplies browser services without coupling the model to JavaScript.
type BrowserHost struct {
	RunPane          func(context.Context, int, PaneRequest) (string, error)
	Size             func() (int, int)
	InputArea        func(x, y, width, height int, focused bool)
	RepositoryLink   func(enabled bool)
	TextMenu         func(column int, visible, dirty, inputFocused bool, items []string)
	TaskMenu         func(column int, visible, dirty, inputFocused bool, items []TaskMenuItem)
	OpenTextMenu     func()
	OpenFocusedText  func()
	SaveFocusedText  func()
	WriteText        func(action, name, text string) (bool, error)
	Hover            func(clickable bool)
	About            func(title, description, repository string)
	ShareLoaded      func(string)
	ShareBase        func() string
	PhoneOrientation func() string
	LoadInputIcons   func() string
	SaveInputIcons   func(string) error
	Load             func() ([]byte, error)
	Save             func([]byte) error
	Run              func(context.Context, int, string, []string) (string, error)
	Edit             func(kind, text string, readonly bool, validate func(string) error) (string, bool, error)
	EditAt           func(kind, text string, readonly bool, line int, validate func(string) error) (string, bool, error)
	File             func(section string, writing bool) ([]byte, bool, error)
	Download         func(name, text string) error
	Copy             func(string) error
}

// BrowserAction is a command sent by the browser toolbar or editor.
type BrowserAction struct{ Name, Text string }

type browserEditResult struct {
	kind, text string
	apply      bool
	err        error
}

func (w *Workspace) browserAction(a BrowserAction) Command {
	switch a.Name {
	case "task-menu-hover":
		return w.setHover(Focus{}, true, a.Text)
	case "about":
		return w.action("about")
	case "command":
		return w.action("command")
	case "shortcuts":
		return w.action("help")
	case "options":
		return w.action("config")
	case "text-opened":
		return w.browserTextOpened(a.Text)
	case "text-save":
		return w.browserTextWrite("Save")
	case "text-export":
		return w.browserTextWrite("Save to")
	case "text-error":
		return w.Notice.Show(a.Text)
	case "copy":
		return w.CopyText(CopyPane, w.focusedPaneText(), w.Host.Copy)
	case "share":
		return w.action("share")
	case "paste":
		if ok, cmd := w.ImportShare(a.Text); ok {
			return cmd
		}
		w.SetFocus(Focus{Kind: "input"})
		w.Input.InsertString(a.Text)
		return w.changed()
	case "settings":
		return w.action("edit-settings")
	case "status":
		w.Status = a.Text
	}
	return nil
}

func (w *Workspace) BrowserEdit(kind, text string, readonly bool) Command {
	w.Editing = true
	edit := w.Host.Edit
	if kind == "input" {
		w.inputEditorPosition = w.Input.CursorPosition()
		if editAt := w.Host.EditAt; editAt != nil {
			line := w.inputEditorPosition.Row + 1
			edit = func(kind, text string, readonly bool, validate func(string) error) (string, bool, error) {
				return editAt(kind, text, readonly, line, validate)
			}
		}
	}
	validate := func(text string) error {
		if kind == "settings" && w.Bindings.ValidateSession != nil {
			return w.Bindings.ValidateSession([]byte(text))
		}
		return nil
	}
	return func() any {
		text, apply, err := edit(kind, text, readonly, validate)
		return browserEditResult{kind, text, apply, err}
	}
}

func (w *Workspace) finishBrowserEdit(v browserEditResult) Command {
	w.Editing = false
	if v.err != nil {
		w.Status = v.err.Error()
		return nil
	}
	if !v.apply || v.kind == "preview" {
		return nil
	}
	if v.kind == "input" {
		w.applyInputEditorText(v.text)
		return Batch(w.changed(), w.Notice.Show("Edits applied"))
	}
	cmd, err := w.restoreSession([]byte(v.text), v.kind == "settings")
	if err != nil {
		w.Status = err.Error()
	}
	return cmd
}

func (w *Workspace) restoreSession(data []byte, edited bool) (Command, error) {
	if err := w.Bindings.LoadSession(data); err != nil {
		return nil, err
	}
	for i := range w.Panes {
		w.Panes[i].Generation++
		w.Panes[i].SetContent("")
	}
	if edited {
		return w.RunAllWithNotice("Settings saved"), nil
	}
	return w.RunAll(), nil
}
