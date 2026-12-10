// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"github.com/climit-cc/climit/event"
	"github.com/yaml/bubbles/v2/textinput"
	"github.com/yaml/bubbles/v2/viewport"
)

// OutputView is a terminal viewport initialized in terminal cells.
type OutputView struct{ viewport.Model }

func NewOutputView(width, height int) OutputView {
	return OutputView{viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))}
}

func (v *OutputView) Handle(msg any) Command {
	next, cmd := v.Update(event.Native(msg))
	v.Model = next
	return event.FromCommand(cmd)
}

// FieldInput edits a single value in a settings form.
type FieldInput struct{ textinput.Model }

func NewFieldInput() FieldInput { return FieldInput{textinput.New()} }
func (f *FieldInput) Handle(msg any) Command {
	next, cmd := f.Update(event.Native(msg))
	f.Model = next
	return event.FromCommand(cmd)
}

func FieldBlink() any                { return textinput.Blink() }
func (f *FieldInput) Focus() Command { return event.FromCommand(f.Model.Focus()) }
