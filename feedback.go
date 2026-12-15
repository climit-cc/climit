// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"
	"time"
)

type CopyKind int

const (
	CopyPane CopyKind = iota
	CopyCommand
	CopyLink
)

type copyResult struct {
	kind       CopyKind
	generation int
	text       string
	err        error
}

type shareStatusExpired struct {
	generation int
	status     string
}

type openResult struct{ err error }

func (w *Workspace) OpenURL(link string, open func(string) error) Command {
	return Batch(w.Notice.Show("Opening browser..."), func() any {
		return openResult{open(link)}
	})
}

func (w *Workspace) CancelCopy() { w.copyGeneration++ }

func (w *Workspace) CopyText(kind CopyKind, text string, write func(string) error) Command {
	w.CancelCopy()
	generation := w.copyGeneration
	if kind == CopyLink {
		w.Status = "Copying session URL..."
	}
	return func() any { return copyResult{kind, generation, text, write(text)} }
}

// HandleFeedback applies asynchronous clipboard and browser-open results.
func (w *Workspace) HandleFeedback(msg any) (Command, bool) {
	switch v := msg.(type) {
	case shareStatusExpired:
		if v.generation == w.copyGeneration && w.Status == v.status {
			w.Status = "Ready"
		}
	case openResult:
		if v.err == nil {
			return w.Notice.Show("Browser open request sent"), true
		}
		if w.Notice.Text == "Opening browser..." {
			w.Notice.Text = ""
		}
		w.Status = "Could not open browser: " + v.err.Error() + ". Use Share to copy the URL."
	case copyResult:
		if v.generation == w.copyGeneration {
			return w.finishCopy(v), true
		}
	default:
		return nil, false
	}
	return nil, true
}

func (w *Workspace) finishCopy(v copyResult) Command {
	if v.err != nil {
		switch v.kind {
		case CopyCommand:
			w.ModalTitle = strings.ReplaceAll(w.ModalTitle, "Copying command...", "Clipboard copy failed.")
			w.Status = v.err.Error()
		case CopyLink:
			w.Status = "Session URL copy failed: " + v.err.Error()
			if !w.Browser {
				w.ModalTitle, w.Modal, w.Scroll = "Share session - select and copy the URL", v.text, 0
			}
		case CopyPane:
			w.Status = "Clipboard unavailable. Select and copy the preview."
		}
		if w.Browser && w.Bindings.Preview != nil {
			return w.Bindings.Preview(v.text)
		}
		if w.Host != nil && w.Host.Edit != nil {
			return w.BrowserEdit("preview", v.text, true)
		}
		return nil
	}
	notice := "Copied"
	switch v.kind {
	case CopyCommand:
		w.ModalTitle = strings.ReplaceAll(w.ModalTitle, "Copying command...", "Cmd copied to clipboard.")
	case CopyLink:
		notice = "Share URL copied"
		if w.Status == "Copying session URL..." {
			w.Status = "Ready"
		}
		if len(v.text) > 8192 {
			w.Status = "Long link; some sharing apps may truncate it."
			expired := shareStatusExpired{v.generation, w.Status}
			return Batch(w.Notice.Show(notice), After(5*time.Second, func(time.Time) any { return expired }))
		}
	}
	return w.Notice.Show(notice)
}
