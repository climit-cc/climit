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
	Hover            func(clickable bool)
	About            func(title, description, repository string)
	ShareLoaded      func(string)
	ShareBase        func() string
	PhoneOrientation func() string
	Load             func() ([]byte, error)
	Save             func([]byte) error
	Run              func(context.Context, int, string, []string) (string, error)
	Edit             func(kind, text string, readonly bool, validate func(string) error) (string, bool, error)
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
	case "about":
		return w.action("title")
	case "copy":
		text := w.Input.Value()
		if w.Focus.Kind != "input" {
			text = w.Panes[w.Active].Raw
		}
		return w.CopyText(CopyPane, text, w.Host.Copy)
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
	validate := func(text string) error {
		if kind == "settings" && w.Bindings.ValidateSession != nil {
			return w.Bindings.ValidateSession([]byte(text))
		}
		return nil
	}
	return func() any {
		text, apply, err := w.Host.Edit(kind, text, readonly, validate)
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
		w.Input.SetValue(v.text)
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
