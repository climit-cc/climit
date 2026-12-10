// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/climit-cc/climit/textarea"
	"github.com/glojurelang/glojure/pkg/lang"
)

// SessionDocument contains the live state shared by terminal and browser sessions.
// Applications can embed it in a document with additional metadata.
type SessionDocument[O any] struct {
	WorkspaceSettings `yaml:",inline"`
	Input             string    `yaml:"input"`
	Outputs           map[int]O `yaml:"outputs"`
}

// SessionAdapter connects the application's document format to the workspace.
type SessionAdapter[S, O any] struct {
	Document      func(*S) *SessionDocument[O]
	Decode        func([]byte) (S, error)
	Encode        func(S) ([]byte, error)
	Text          func(*O) **string
	EqualSettings func(O, O) bool
	DefaultOutput func() O
	CloneSettings func(O) O
	Format        func(*O) *string
	Fields        func(*O) *FieldValues
}

type SessionApplication[S, O any] struct {
	*Workspace
	state          *S
	adapter        SessionAdapter[S, O]
	panel          PanelExtensions
	plugins        *PluginAdapter[O]
	SelectedPlugin PluginControl
	menuLabels     []string
	applyChoice    func(int) Command
}

func NewSessionApplication[S, O any](d *Definition, input *textarea.Model, state *S, a SessionAdapter[S, O]) *SessionApplication[S, O] {
	s := &SessionApplication[S, O]{state: state, adapter: a}
	s.Workspace = NewWorkspace(d, &a.Document(state).WorkspaceSettings, input)
	s.Bindings.PaneAction = s.changePanes
	s.Bindings.Format = func(slot int) int {
		o := s.document().Outputs[slot+1]
		id := *a.Format(&o)
		return max(0, slices.IndexFunc(d.Formats, func(f Format) bool { return f.ID == id }))
	}
	if a.Encode != nil {
		s.Bindings.EncodeSession = func() ([]byte, error) {
			s.document().Input = input.Value()
			return a.Encode(*state)
		}
	}
	if a.Decode != nil {
		s.Bindings.ValidateSession = func(data []byte) error { _, err := a.Decode(data); return err }
		s.Bindings.LoadSession = func(data []byte) error {
			next, err := a.Decode(data)
			if err != nil {
				return err
			}
			s.StopPanes()
			s.apply(next)
			return nil
		}
		s.Bindings.ReloadSession = s.reload
	}
	s.Bindings.OutputText = func(slot int) string {
		o := s.document().Outputs[slot+1]
		if text := *a.Text(&o); text != nil {
			return *text
		}
		return ""
	}
	s.Bindings.Result = func(r Result) {
		out := s.document().Outputs
		o := out[r.Slot+1]
		*a.Text(&o) = &r.Text
		out[r.Slot+1] = o
		if s.Invalid == "" && !s.Editing {
			if err := s.SaveSession(); err != nil {
				s.Status = err.Error()
			}
		}
	}
	return s
}

func (s *SessionApplication[S, O]) document() *SessionDocument[O] { return s.adapter.Document(s.state) }

var reorderSession = ys.Function("climit.lifecycle", "reorder")
var updateSessionOutputs = ys.Function("climit.lifecycle", "update-outputs")

// changePanes maps new slots to their previous outputs. Generations belong
// to slots so a late result cannot overwrite the replacement configuration.
func (s *SessionApplication[S, O]) changePanes(key string) Command {
	d := s.document()
	n := d.Count
	focus, order := paneChange(key, n, s.Active, s.Definition.MaxOutputs)
	if order == nil {
		return nil
	}
	old := maps.Clone(d.Outputs)
	oldPanes := slices.Clone(s.Panes)
	clearSlot := ys.IndexAction(func(i int) {
		p := &s.Panes[i]
		p.Stop()
		p.SelectedControl = 0
		p.View.SetYOffset(0)
		p.SetContent("")
		p.Status = ""
	})
	replace := lang.NewFnFunc3(func(slot, source, duplicate any) any {
		i, src := ys.Int(slot), ys.Int(source)
		o := old[src+1]
		if duplicate.(bool) {
			o = s.adapter.CloneSettings(o)
		}
		d.Outputs[i+1] = o
		p := &s.Panes[i]
		p.SetContent(oldPanes[src].Raw)
		p.Status = oldPanes[src].Status
		if last := oldPanes[src].displayed; last != nil {
			run := *last
			run.slot = i
			p.displayed = &run
		}
		return p.Status
	})
	finish := lang.NewFnFunc2(func(count, active any) any {
		d.Count = ys.Int(count)
		s.SetFocus(Focus{"output", ys.Int(active)})
		s.SyncSession()
		if err := s.saveSettings(); err != nil {
			s.Status = err.Error()
		}
		return nil
	})
	var cmds []Command
	reorderSession(ys.Ints(order), n, key, focus, s.Settings.Live, lang.NewVector(
		clearSlot, ys.IndexAction(func(number int) { delete(d.Outputs, number) }),
		replace, finish, ys.IndexAction(func(i int) { cmds = append(cmds, s.RunPane(i)) })))
	return Batch(cmds...)
}

func (s *SessionApplication[S, O]) SyncSession() {
	if s.Host != nil {
		s.Settings.Live, s.Settings.Mouse = true, true
	}
	s.SyncFocus()
}

func (s *SessionApplication[S, O]) apply(next S) {
	*s.state = next
	s.Input.SetValue(s.document().Input)
	s.Invalid = ""
	s.SyncSession()
}

func (s *SessionApplication[S, O]) reload(data []byte) Command {
	next, err := s.adapter.Decode(data)
	if err != nil {
		s.Invalid = err.Error()
		return nil
	}
	before := *s.state
	old := s.adapter.Document(&before)
	s.apply(next)
	if err = s.SaveSession(); err != nil {
		s.apply(before)
		s.Invalid = err.Error()
		return nil
	}
	return s.ResumeSession(old.WorkspaceSettings, old.Input != s.document().Input, func(slot int) bool {
		return !s.adapter.EqualSettings(old.Outputs[slot+1], s.document().Outputs[slot+1])
	})
}

var sessionFormatLimit = ys.Function("climit.lifecycle", "format-limit")
var restoreOutputs = ys.Function("climit.lifecycle", "restore")
var resizeOutputs = ys.Function("climit.lifecycle", "resize")
var startupOverrides = ys.Function("climit.lifecycle", "start-overrides")

func formatLimitError(formats []string, limit int) error {
	if message := sessionFormatLimit(ys.Strings(formats), limit); message != nil {
		return errors.New(message.(string))
	}
	return nil
}

// RestoreSession applies startup overrides after loading the selected document.
func (s *SessionApplication[S, O]) RestoreSession(path string, homeTemplate, example bool, formats []string) error {
	if err := formatLimitError(formats, len(s.Panes)); err != nil {
		return err
	}
	var err error
	if s.adapter.Decode != nil {
		err = s.ReadInitialSession(path, homeTemplate, func(data []byte) error {
			next, err := s.adapter.Decode(data)
			if err == nil {
				*s.state = next
				s.Input.SetValue(s.document().Input)
			}
			return err
		})
	}
	d := s.document()
	setFormat := lang.NewFnFunc2(func(number, format any) any {
		i := ys.Int(number)
		o, ok := d.Outputs[i]
		if !ok {
			o = s.adapter.DefaultOutput()
		}
		*s.adapter.Format(&o) = format.(string)
		*s.adapter.Text(&o) = nil
		d.Outputs[i] = o
		return nil
	})
	resetExample := lang.NewFnFunc0(func() any {
		s.Input.SetValue(s.Definition.Input)
		for i, o := range d.Outputs {
			*s.adapter.Text(&o) = nil
			d.Outputs[i] = o
		}
		return nil
	})
	restoreOutputs(ys.Strings(formats), len(s.Panes), example, lang.NewVector(
		ys.IndexAction(func(n int) { d.Count = n }), setFormat,
		ys.IndexAction(func(i int) { delete(d.Outputs, i) }), resetExample))
	d.Input = s.Input.Value()
	s.SyncSession()
	for i := range d.Count {
		o := d.Outputs[i+1]
		if text := *s.adapter.Text(&o); text != nil {
			s.Panes[i].SetContent(*text)
		}
	}
	return err
}

func (s *SessionApplication[S, O]) ResizeOutputs(old int) {
	d := s.document()
	duplicate := lang.NewFnFunc2(func(source, dest any) any {
		o := s.adapter.CloneSettings(d.Outputs[ys.Int(source)])
		*s.adapter.Text(&o) = nil
		d.Outputs[ys.Int(dest)] = o
		return nil
	})
	resizeOutputs(old, d.Count, len(s.Panes), duplicate,
		ys.IndexAction(func(i int) { delete(d.Outputs, i) }))
	s.SyncSession()
}

func (s *SessionApplication[S, O]) SaveOutput(o O) Command {
	outputs := s.document().Outputs
	previous := outputs[s.Active+1]
	// A background run can finish while the settings editor is open.
	*s.adapter.Text(&o) = *s.adapter.Text(&previous)
	changed := !s.adapter.EqualSettings(previous, o)
	outputs[s.Active+1] = o
	s.SyncSession()
	if err := s.SaveSession(); err != nil {
		s.Status = err.Error()
		return nil
	}
	if changed {
		return s.RunPane(s.Active)
	}
	return nil
}

func (s *SessionApplication[S, O]) ResetOutput() Command {
	s.Panes[s.Active].SetContent("")
	s.document().Outputs[s.Active+1] = s.adapter.DefaultOutput()
	s.SyncSession()
	if err := s.SaveSession(); err != nil {
		s.Status = err.Error()
		return nil
	}
	return Batch(s.RunPane(s.Active), s.Notice.Show("Output options reset"))
}

// UpdateOutputs prepares all replacements before saving a multi-pane edit.
func (s *SessionApplication[S, O]) UpdateOutputs(slots []int, update func(O) (O, error)) (Command, error) {
	doc := s.document()
	next := maps.Clone(doc.Outputs)
	prepare := lang.NewFnFunc1(func(number any) any {
		i := ys.Int(number)
		o, err := update(s.adapter.CloneSettings(next[i]))
		if err != nil {
			return fmt.Errorf("OUTPUT-%d: %w", i, err)
		}
		next[i] = o
		return nil
	})
	commit := lang.NewFnFunc0(func() any {
		before := doc.Outputs
		doc.Outputs = next
		if err := s.SaveSession(); err != nil {
			doc.Outputs = before
			return err
		}
		s.SyncSession()
		return nil
	})
	var cmds []Command
	result := updateSessionOutputs(ys.Ints(slots), doc.Count, prepare,
		lang.NewFnFunc0(func() any { return errors.New("destination output was removed") }),
		commit, ys.IndexAction(func(i int) { cmds = append(cmds, s.RunPane(i)) }))
	if result != nil {
		return nil, result.(error)
	}
	return Batch(cmds...), nil
}

// StartSession opens a terminal session, applying explicit input and processing
// arguments after loading the saved document.
func StartSession[S, O any](d *Definition, args, formats []string, example bool,
	open func(*textarea.Model) (*SessionApplication[S, O], error), parse func([]string) (O, error),
) error {
	if err := formatLimitError(formats, d.MaxOutputs); err != nil {
		return err
	}
	flags, operand, err := d.SplitInputArgs(args)
	if err != nil {
		return err
	}
	input, external, err := d.TerminalInput(operand, example)
	if err != nil {
		return err
	}
	text := input.Value()
	s, err := open(input)
	if err != nil {
		return err
	}
	if external && !example {
		input.SetValue(text)
	}
	applyOutput := lang.NewFnFunc2(func(number, format any) any {
		o, err := parse(flags)
		if err != nil {
			return err
		}
		if format != nil {
			*s.adapter.Format(&o) = format.(string)
		}
		s.document().Outputs[ys.Int(number)] = o
		return nil
	})
	if result := startupOverrides(ys.Strings(flags), ys.Strings(formats), s.Invalid != "",
		applyOutput, lang.NewFnFunc0(func() any { s.SyncSession(); return nil })); result != nil {
		return result.(error)
	}
	return RunTerminal(s.Workspace)
}
