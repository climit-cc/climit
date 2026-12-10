// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/climit-cc/climit/event"
)

type TransferScope uint64

const (
	CopyTo = iota
	CopyFrom
	WriteFile
	ReadFile
)

type TransferCategory struct {
	Name  string
	Scope TransferScope
}

// TransferCategories assigns one selection bit to each declared group.
func (d Definition) TransferCategories() []TransferCategory {
	var categories []TransferCategory
	for i, name := range d.CopySettings {
		categories = append(categories, TransferCategory{Name: name, Scope: 1 << i})
	}
	return categories
}

// ClearSettings removes exactly the keys owned by the selected groups.
func (d Definition) ClearSettings(fields map[string]any, scope TransferScope) {
	for _, category := range d.TransferCategories() {
		if scope&category.Scope != 0 {
			for _, key := range d.SettingsKeys(category.Name) {
				delete(fields, key)
			}
		}
	}
}

type TransferRequest struct {
	Slot, Action int
	Scope        TransferScope
}
type TransferSection struct {
	Scope    TransferScope
	Filename FieldInput
}
type TransferDialog struct {
	TransferRequest
	Sections                      [4]TransferSection
	Destinations                  []bool
	Source, Field, Column, Scroll int
	Confirm, Error                string
	Busy                          bool
	workspace                     *Workspace
	categories                    []TransferCategory
	all                           TransferScope
	codec                         TransferCodec
	submit                        func() Command
	close                         func()
}

func (w *Workspace) NewTransfer(categories []TransferCategory, submit func() Command, close func()) *TransferDialog {
	d := &TransferDialog{
		TransferRequest: TransferRequest{Slot: w.Active}, workspace: w, categories: categories,
		Destinations: make([]bool, w.Settings.Count), submit: submit, close: close,
	}
	for _, c := range categories {
		d.all |= c.Scope
	}
	for i := range d.Sections {
		d.Sections[i].Filename = NewFieldInput()
	}
	if others := d.targets(); len(others) > 0 {
		d.Source = others[0]
	}
	d.MoveFocus(1, true)
	return d
}

func (d *TransferDialog) targets() []int {
	var targets []int
	for i := range len(d.Destinations) {
		if i != d.Slot {
			targets = append(targets, i)
		}
	}
	return targets
}

func (d *TransferDialog) CheckedTargets() []int {
	var checked []int
	for _, i := range d.targets() {
		if d.Destinations[i] {
			checked = append(checked, i)
		}
	}
	return checked
}

func (d *TransferDialog) pack(controls []Control, indent int) []FormRow {
	return PackControls(controls, d.Width()-4, indent)
}

func (d *TransferDialog) MoveFocus(delta int, across bool) Command {
	rows := d.Rows()
	if across && d.Field < len(rows) {
		controls := rows[d.Field].Controls
		for column := d.Column + delta; column >= 0 && column < len(controls); column += delta {
			if controls[column].Activate != nil {
				return d.FocusRow(d.Field, column, rows[d.Field])
			}
		}
	}
	for i := 1; i <= len(rows); i++ {
		index := (d.Field + delta*i + len(rows)) % len(rows)
		row := rows[index]
		if row.Input != nil {
			return d.FocusRow(index, 0, row)
		}
		for j := range row.Controls {
			column := j
			if across && delta < 0 {
				column = len(row.Controls) - 1 - j
			}
			if row.Controls[column].Activate != nil {
				return d.FocusRow(index, column, row)
			}
		}
	}
	return nil
}

func (d *TransferDialog) FocusRow(index, column int, row FormRow) Command {
	if d.Error != "" {
		if index > d.Field {
			index--
		}
		d.Error = ""
	}
	d.Field, d.Column = index, column
	for i := range d.Sections {
		d.Sections[i].Filename.Blur()
	}
	visible := max(1, d.maxHeight()-2)
	d.Scroll = min(max(d.Scroll, index-visible+1), index)
	if row.Input != nil {
		row.Input.SetWidth(max(1, min(46, d.workspace.Width-16)))
		return row.Input.Focus()
	}
	return nil
}

func (d *TransferDialog) Handle(msg any) Command {
	if d.Busy {
		return nil
	}
	if key, ok := msg.(event.Key); ok {
		name := key.String()
		if name == "esc" {
			d.close()
			return nil
		}
		if d.Confirm != "" {
			switch name {
			case "y":
				return d.submit()
			case "n":
				d.close()
			}
			return nil
		}
		switch name {
		case "tab":
			return d.MoveFocus(1, true)
		case "shift+tab":
			return d.MoveFocus(-1, true)
		case "down":
			return d.MoveFocus(1, false)
		case "up":
			return d.MoveFocus(-1, false)
		case "left", "right":
			if row := d.Rows()[d.Field]; row.Input == nil {
				delta := 1
				if name == "left" {
					delta = -1
				}
				return d.MoveFocus(delta, true)
			}
		case "enter", "space":
			row := d.Rows()[d.Field]
			if d.Column < len(row.Controls) {
				if activate := row.Controls[d.Column].Activate; activate != nil {
					return activate()
				}
			}
			if name == "enter" {
				return d.MoveFocus(1, true)
			}
		}
	}
	for i := range d.Sections {
		field := &d.Sections[i].Filename
		if field.Focused() {
			return field.Handle(msg)
		}
	}
	return nil
}

func (d *TransferDialog) Rows() []FormRow {
	cancel := transferButton("[Cancel]", func() Command {
		d.close()
		return nil
	})
	if d.Confirm != "" {
		return []FormRow{
			{Text: "Overwrite " + d.Confirm + "?"},
			transferButton("[Overwrite]", d.submit),
			cancel,
			{Text: "Y: overwrite  Esc: cancel"},
		}
	}
	rows := []FormRow{{Text: fmt.Sprintf("Copy Settings for OUTPUT-%d", d.Slot+1)}}
	others := d.targets()
	for operation, title := range []string{"Copy to", "Copy from", "Write to file", "Read from file"} {
		rows = append(rows, FormRow{}, FormRow{Text: title + ":"})
		section := &d.Sections[operation]
		ready := true
		switch operation {
		case CopyTo:
			selected := d.CheckedTargets()
			ready = len(selected) != 0
			all := ready && len(selected) == len(others)
			targets := []Control{transferCheckbox("All", all, func() {
				for _, slot := range others {
					d.Destinations[slot] = !all
				}
			})}
			if len(others) == 0 {
				targets[0].Activate = nil
			}
			for _, slot := range others {
				label := fmt.Sprintf("OUTPUT-%d", slot+1)
				targets = append(targets, transferCheckbox(label, d.Destinations[slot], func() {
					d.Destinations[slot] = !d.Destinations[slot]
				}))
			}
			rows = append(rows, d.pack(targets, 0)...)
		case CopyFrom:
			ready = len(others) != 0
			var sources []Control
			for _, slot := range others {
				marker := "( ) "
				if slot == d.Source {
					marker = "(*) "
				}
				sources = append(sources, Control{
					Label:    fmt.Sprintf("%sOUTPUT-%d", marker, slot+1),
					Activate: func() Command { d.Source = slot; return nil },
				})
			}
			// Align the first source with Options, after the All checkbox.
			indent := min(len("[ ] All  "), max(0, d.Width()-4-len("( ) OUTPUT-1")))
			rows = append(rows, d.pack(sources, indent)...)
		default:
			if !d.workspace.Browser {
				rows = append(rows, FormRow{Text: "Filename: " + section.Filename.View(), Input: &section.Filename})
				ready = strings.TrimSpace(section.Filename.Value()) != ""
			}
		}
		categories := []Control{transferCheckbox("All", section.Scope == d.all, func() {
			if section.Scope == d.all {
				section.Scope = 0
			} else {
				section.Scope = d.all
			}
		})}
		for _, category := range d.categories {
			control := transferCheckbox(category.Name, section.Scope&category.Scope != 0, func() {
				section.Scope ^= category.Scope
			})
			control.Padding = max(0, len("OUTPUT-1")-len(category.Name))
			categories = append(categories, control)
		}
		rows = append(rows, d.pack(categories, 0)...)
		button := []string{"[Copy]", "[Copy]", "[Write]", "[Read]"}[operation]
		var activate func() Command
		if ready && section.Scope != 0 {
			activate = func() Command {
				d.Action, d.Scope = operation, section.Scope
				return d.submit()
			}
		}
		rows = append(rows, transferButton(button, activate))
	}
	if d.Error != "" {
		// Keep the error near the control that triggered it, even in a short vied.
		row := min(d.Field+1, len(rows))
		rows = slices.Insert(rows, row, FormRow{Text: d.Error})
	}
	return append(rows, FormRow{}, cancel)
}

func transferButton(label string, activate func() Command) FormRow {
	return FormRow{Controls: []Control{{Label: label, Activate: activate}}}
}

func transferCheckbox(label string, checked bool, toggle func()) Control {
	mark := "[ ] "
	if checked {
		mark = "[x] "
	}
	return Control{Label: mark + label, Activate: func() Command {
		toggle()
		return nil
	}}
}

func (d *TransferDialog) Width() int {
	return max(1, min(84, d.workspace.Width))
}

func (d *TransferDialog) maxHeight() int {
	return max(1, d.workspace.Height-2)
}

// geometry is shared by rendering and pointer hit testing.
func (d *TransferDialog) geometry() (Rect, []FormRow, int) {
	rows := d.Rows()
	width := d.Width()
	height := min(d.maxHeight(), len(rows)+2)
	visible := max(1, height-2)
	offset := min(max(0, d.Scroll), max(0, len(rows)-visible))
	if d.Confirm != "" {
		offset = 0
	}
	return Rect{(d.workspace.Width - width) / 2, (d.workspace.Height - height) / 2, width, height},
		rows[offset:min(len(rows), offset+visible)], offset
}

func (d *TransferDialog) View() (Rect, string) {
	r, rows, offset := d.geometry()
	focus := -1
	if d.Confirm == "" {
		focus = d.Field - offset
	}
	return r, FormView(rows, r.W, focus, d.Column)
}

func (d *TransferDialog) Mouse(pointer event.Pointer) Command {
	if d.Busy {
		return nil
	}
	r, rows, offset := d.geometry()
	if wheel := pointer; wheel.Kind == event.Wheel && r.Contains(wheel.X, wheel.Y) && d.Confirm == "" {
		switch wheel.Button {
		case event.WheelDown:
			d.Scroll = min(offset+3, max(0, len(d.Rows())-len(rows)))
		case event.WheelUp:
			d.Scroll = max(0, offset-3)
		}
		return nil
	}
	click, ok := pointer, pointer.Kind == event.Press
	if !ok || click.Button != event.Left {
		return nil
	}
	if !r.Contains(click.X, click.Y) {
		d.close()
		return nil
	}
	i := click.Y - r.Y - 1
	if i < 0 || i >= len(rows) {
		return nil
	}
	row := rows[i]
	if row.Input != nil {
		return d.FocusRow(offset+i, 0, row)
	}
	if column := row.ControlAt(click.X - r.X - 3); column >= 0 {
		d.FocusRow(offset+i, column, row)
		return row.Controls[column].Activate()
	}
	return nil
}

// TransferOperations binds application serialization to the settings dialog.
type TransferOperations struct {
	Base     string
	Path     func(string) string
	Snapshot func(TransferRequest) (map[string]any, error)
	Apply    func(map[string]any, []int, string) Command
	Decode   func([]byte) (map[string]any, error)
	Write    func(string, []byte, TransferRequest) error
	Browser  *TransferFiles
}

func (d *TransferDialog) Submit(ops TransferOperations) Command {
	fail := func(err error) Command {
		d.Error = err.Error()
		return nil
	}
	if d.Scope == 0 {
		return fail(errors.New("select at least one settings category"))
	}
	switch d.Action {
	case CopyTo, CopyFrom:
		transfer := d.TransferRequest
		var targets []int
		if d.Action == CopyFrom {
			transfer.Slot = d.Source
			targets = []int{d.Slot}
		} else {
			targets = d.CheckedTargets()
		}
		if len(targets) == 0 {
			return fail(errors.New("select a destination output"))
		}
		data, err := ops.Snapshot(transfer)
		if err != nil {
			return fail(err)
		}
		return ops.Apply(data, targets, ops.Base)
	case ReadFile, WriteFile:
		if ops.Browser != nil {
			return d.browserFile(ops)
		}
		value := strings.TrimSpace(d.Sections[d.Action].Filename.Value())
		if value == "" {
			return fail(errors.New("filename is required"))
		}
		path := ops.Path(value)
		if d.Action == ReadFile {
			data, err := os.ReadFile(path)
			if err != nil {
				return fail(err)
			}
			fields, err := ops.Decode(data)
			if err != nil {
				return fail(err)
			}
			return ops.Apply(fields, []int{d.Slot}, filepath.Dir(path))
		}
		old, err := os.ReadFile(path)
		if err == nil && d.Confirm == "" {
			d.Confirm = path
			return nil
		}
		if err != nil && !os.IsNotExist(err) {
			return fail(err)
		}
		if err := ops.Write(path, old, d.TransferRequest); err != nil {
			d.Confirm = ""
			return fail(err)
		}
		d.workspace.Status = "Settings written to " + path
		d.close()
		return d.workspace.Notice.Show("Settings written")
	}
	return nil
}

// TransferFiles supplies the browser file picker and download action.
type TransferFiles struct {
	Name     string
	Select   func(string, bool) ([]byte, bool, error)
	Download func(string, string) error
	Merge    func([]byte, map[string]any, TransferScope) ([]byte, error)
}

type TransferResult struct {
	ops    TransferOperations
	dialog *TransferDialog
	fresh  map[string]any
	data   []byte
	apply  bool
	err    error
}

func (d *TransferDialog) browserFile(ops TransferOperations) Command {
	writing := d.Action == WriteFile
	var fresh map[string]any
	if writing {
		var err error
		fresh, err = ops.Snapshot(d.TransferRequest)
		if err != nil {
			d.Error = err.Error()
			return nil
		}
	}
	d.Busy = true
	var names []string
	for _, category := range d.categories {
		if d.Scope&category.Scope != 0 {
			names = append(names, category.Name)
		}
	}
	section := strings.Join(names, " + ")
	return func() any {
		data, apply, err := ops.Browser.Select(section, writing)
		return TransferResult{ops: ops, dialog: d, data: data, fresh: fresh, apply: apply, err: err}
	}
}

func (d *TransferDialog) Finish(result TransferResult) Command {
	if d == nil || d != result.dialog {
		return nil
	}
	d.Busy = false
	if result.err != nil {
		d.Error = result.err.Error()
		return nil
	}
	if !result.apply {
		d.close()
		return nil
	}
	if d.Action == ReadFile {
		data, err := result.ops.Decode(result.data)
		if err != nil {
			d.Error = err.Error()
			return nil
		}
		return result.ops.Apply(data, []int{d.Slot}, "")
	}
	data, err := result.ops.Browser.Merge(result.data, result.fresh, d.Scope)
	if err == nil {
		err = result.ops.Browser.Download(result.ops.Browser.Name, string(data))
	}
	if err != nil {
		d.Error = err.Error()
		return nil
	}
	d.close()
	return d.workspace.Notice.Show("Settings exported")
}

// TransferCodec supplies the host's settings format and transactional update.
type TransferCodec struct {
	Snapshot func(TransferRequest) (map[string]any, error)
	Apply    func(map[string]any, []int, TransferScope, string) (Command, error)
	Decode   func([]byte) (map[string]any, error)
	Merge    func([]byte, map[string]any, TransferScope) ([]byte, error)
}

func (w *Workspace) OpenTransfer(categories []TransferCategory, codec TransferCodec, closed func()) Command {
	close := func() {
		w.Transfer = nil
		if closed != nil {
			closed()
		}
	}
	w.Transfer = w.NewTransfer(categories, w.SubmitTransfer, close)
	w.Transfer.codec = codec
	return nil
}

func (w *Workspace) SubmitTransfer() Command {
	d := w.Transfer
	ops := TransferOperations{
		Base:     filepath.Dir(w.SessionPath),
		Path:     w.SessionRelativePath,
		Snapshot: d.codec.Snapshot,
		Apply:    d.ApplySettings,
		Decode:   d.codec.Decode,
		Write:    d.writeSettings,
	}
	if w.Host != nil {
		ops.Browser = &TransferFiles{
			Name:   w.Definition.SettingsFile,
			Select: w.Host.File, Download: w.Host.Download, Merge: d.codec.Merge,
		}
	}
	return d.Submit(ops)
}

func (d *TransferDialog) ApplySettings(data map[string]any, targets []int, base string) Command {
	cmd, err := d.codec.Apply(data, targets, d.Scope, base)
	if err != nil {
		d.Error = err.Error()
		return nil
	}
	d.close()
	message := "Settings loaded"
	if d.Action == CopyTo || d.Action == CopyFrom {
		message = "Copied"
	}
	return Batch(cmd, d.workspace.Notice.Show(message))
}

func (d *TransferDialog) writeSettings(path string, old []byte, t TransferRequest) error {
	fresh, err := d.codec.Snapshot(t)
	if err != nil {
		return err
	}
	data, err := d.codec.Merge(old, fresh, t.Scope)
	if err != nil {
		return err
	}
	if d.Confirm != "" {
		return SaveFile(path, data)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (w *Workspace) SessionRelativePath(path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(w.SessionPath), path)
	}
	absolute, err := filepath.Abs(path)
	if err == nil {
		return absolute
	}
	return filepath.Clean(path)
}
