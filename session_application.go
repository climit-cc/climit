// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/climit-cc/climit/textarea"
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
	state           *S
	adapter         SessionAdapter[S, O]
	panel           PanelExtensions
	settingsSection *SettingsAdapter[O]
	SelectedSetting SettingsControl
	menuLabels      []string
	applyChoice     func(int) Command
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

// changePanes maps new slots to their previous outputs. Generations belong
// to slots so a late result cannot overwrite the replacement configuration.
func (s *SessionApplication[S, O]) changePanes(key string) Command {
	d := s.document()
	n, active := d.Count, s.Active
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	focus := active
	switch key {
	case "<", ">":
		if n < 2 {
			return nil
		}
		focus = (active + 1) % n
		if key == "<" {
			focus = (active + n - 1) % n
		}
		order[focus], order[active] = order[active], order[focus]
	case "+":
		if n >= s.Definition.MaxOutputs {
			return nil
		}
		focus = active + 1
		order = slices.Insert(order, focus, active)
	case "X":
		if n < 2 {
			return nil
		}
		order = slices.Delete(order, active, active+1)
		focus = min(active, len(order)-1)
	default:
		return nil
	}
	old := maps.Clone(d.Outputs)
	oldPanes := slices.Clone(s.Panes)
	var runs []int
	for i := 0; i < max(n, len(order)); i++ {
		if i < len(order) && order[i] == i {
			continue
		}
		p := &s.Panes[i]
		p.Stop()
		p.SelectedControl = 0
		p.View.SetYOffset(0)
		p.SetContent("")
		p.Status = ""
		if i >= len(order) {
			delete(d.Outputs, i+1)
			continue
		}
		src := order[i]
		o := old[src+1]
		copying := key == "+" && i == focus
		if copying {
			o = s.adapter.CloneSettings(o)
		}
		d.Outputs[i+1] = o
		p.SetContent(oldPanes[src].Raw)
		p.Status = oldPanes[src].Status
		if last := oldPanes[src].displayed; last != nil {
			run := *last
			run.slot = i
			p.displayed = &run
		}
		if p.Status == "Running" || copying && s.Settings.Live {
			runs = append(runs, i)
		}
	}
	d.Count = len(order)
	s.SetFocus(Focus{"output", focus})
	s.SyncSession()
	if err := s.saveSettings(); err != nil {
		s.Status = err.Error()
	}
	var cmds []Command
	for _, i := range runs {
		cmds = append(cmds, s.RunPane(i))
	}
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
	if text := s.document().Input; text != s.Input.Value() {
		s.Input.SetValue(text)
		s.Input.ResetHistory()
	}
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

// RestoreSession applies startup overrides after loading the selected document.
func (s *SessionApplication[S, O]) RestoreSession(path string, homeTemplate, example bool, formats []string) error {
	if len(formats) > len(s.Panes) {
		return fmt.Errorf("TUI accepts at most %d output format flags", len(s.Panes))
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
	if len(formats) > 0 {
		d.Count = len(formats)
		for i := range s.Panes {
			if i >= len(formats) {
				delete(d.Outputs, i+1)
				continue
			}
			o, ok := d.Outputs[i+1]
			if !ok {
				o = s.adapter.DefaultOutput()
			}
			*s.adapter.Format(&o) = formats[i]
			*s.adapter.Text(&o) = nil
			d.Outputs[i+1] = o
		}
	}
	if example {
		s.Input.SetValue(s.Definition.Input)
		for i, o := range d.Outputs {
			*s.adapter.Text(&o) = nil
			d.Outputs[i] = o
		}
	}
	d.Input = s.Input.Value()
	s.Input.ResetHistory()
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
	for i := old + 1; i <= d.Count; i++ {
		o := s.adapter.CloneSettings(d.Outputs[old])
		*s.adapter.Text(&o) = nil
		d.Outputs[i] = o
	}
	for i := d.Count + 1; i <= len(s.Panes); i++ {
		delete(d.Outputs, i)
	}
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
	for _, slot := range slots {
		if slot < 0 || slot >= doc.Count {
			return nil, errors.New("destination output was removed")
		}
		o, err := update(s.adapter.CloneSettings(next[slot+1]))
		if err != nil {
			return nil, fmt.Errorf("OUTPUT-%d: %w", slot+1, err)
		}
		next[slot+1] = o
	}
	before := doc.Outputs
	doc.Outputs = next
	if err := s.SaveSession(); err != nil {
		doc.Outputs = before
		return nil, err
	}
	s.SyncSession()
	var cmds []Command
	for _, slot := range slots {
		cmds = append(cmds, s.RunPane(slot))
	}
	return Batch(cmds...), nil
}

// StartSession opens a terminal session, applying explicit input and processing
// arguments after loading the saved document.
func StartSession[S, O any](d *Definition, args, formats []string, example bool,
	open func(*textarea.Model) (*SessionApplication[S, O], error), parse func([]string) (O, error),
) error {
	return StartSessionWithInput(d, args, formats, example, StartInput{}, open, parse)
}

// StartInput selects explicit content or a file. A pointer preserves empty literal input.
type StartInput struct {
	File    string
	Literal *string
}

func StartSessionWithInput[S, O any](d *Definition, args, formats []string, example bool,
	source StartInput, open func(*textarea.Model) (*SessionApplication[S, O], error), parse func([]string) (O, error),
) error {
	w, err := prepareTerminalSession(d, args, formats, example, source, open, parse)
	if err != nil {
		return err
	}
	return RunTerminal(w)
}

func prepareTerminalSession[S, O any](d *Definition, args, formats []string, example bool,
	source StartInput, open func(*textarea.Model) (*SessionApplication[S, O], error), parse func([]string) (O, error),
) (*Workspace, error) {
	if len(formats) > d.MaxOutputs {
		return nil, fmt.Errorf("TUI accepts at most %d output format flags", d.MaxOutputs)
	}
	flags, operand, err := d.SplitInputArgs(args)
	if err != nil {
		return nil, err
	}
	if source.File != "" && source.Literal != nil || operand != "" && (source.File != "" || source.Literal != nil) {
		return nil, fmt.Errorf("conflicting startup input sources")
	}
	if source.File != "" {
		operand = source.File
	}
	explicit := source.File != "" || source.Literal != nil || (operand != "" && operand != "-")
	var input *textarea.Model
	var external bool
	var opened openedTextFile
	if source.Literal != nil {
		input, external = d.NewInput(), true
		input.SetValue(*source.Literal)
	} else {
		input, external, opened, err = d.terminalInput(operand, example && !explicit)
	}
	if err != nil {
		return nil, err
	}
	text := input.Value()
	s, err := open(input)
	if err != nil {
		return nil, err
	}
	if external && (!example || explicit) {
		input.SetValue(text)
		input.ResetHistory()
		s.openedText = opened
		doc := s.document()
		if doc.Input != text {
			doc.Input = text
			for i, o := range doc.Outputs {
				*s.adapter.Text(&o) = nil
				doc.Outputs[i] = o
			}
			for i := range doc.Count {
				s.Panes[i].SetContent("")
			}
		}
	}
	if len(flags) > 0 && s.Invalid == "" {
		for i := range max(1, len(formats)) {
			o, err := parse(flags)
			if err != nil {
				return nil, err
			}
			if len(formats) > 0 {
				*s.adapter.Format(&o) = formats[i]
			}
			s.document().Outputs[i+1] = o
		}
		s.SyncSession()
	}
	return s.Workspace, nil
}
