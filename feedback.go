// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"github.com/climit-cc/climit/internal/ys"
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
	w.Status = "Opening browser..."
	return func() any { return openResult{open(link)} }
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
		w.Status = "Browser open request sent"
		if v.err != nil {
			w.Status = "Could not open browser: " + v.err.Error() + ". Use Share to copy the URL."
		}
	case copyResult:
		if v.generation == w.copyGeneration {
			return w.finishCopy(v), true
		}
	default:
		return nil, false
	}
	return nil, true
}

var clipboardResult = ys.Function("climit.feedback", "clipboard-result")

func (w *Workspace) finishCopy(v copyResult) Command {
	var message any
	if v.err != nil {
		message = v.err.Error()
	}
	result := clipboardResult(int(v.kind), len(v.text), message, w.Browser, w.ModalTitle, w.Status)
	w.ModalTitle = ys.Item(result, 0).(string)
	w.Status = ys.Item(result, 1).(string)
	if ys.Item(result, 2).(bool) {
		w.Modal, w.Scroll = v.text, 0
	}
	if v.err != nil {
		if w.Browser && w.Bindings.Preview != nil {
			return w.Bindings.Preview(v.text)
		}
		if w.Host != nil && w.Host.Edit != nil {
			return w.BrowserEdit("preview", v.text, true)
		}
		return nil
	}
	notice := w.Notice.Show("Copied")
	if ys.Item(result, 3).(bool) {
		expired := shareStatusExpired{v.generation, w.Status}
		return Batch(notice, After(5*time.Second, func(time.Time) any { return expired }))
	}
	return notice
}
