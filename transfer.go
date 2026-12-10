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
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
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
	cell := nextFormFocus(focusCells(rows), d.Field, d.Column, delta, across)
	if cell != nil {
		field := ys.Int(ys.Item(cell, 0))
		return d.FocusRow(field, ys.Int(ys.Item(cell, 1)), rows[field])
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

var transferKey = ys.Function("climit.forms", "transfer-key")

func (d *TransferDialog) Handle(msg any) Command {
	if d.Busy {
		return nil
	}
	if key, ok := msg.(event.Key); ok {
		var activate func() Command
		var input bool
		rows := d.Rows()
		if d.Field >= 0 && d.Field < len(rows) {
			row := rows[d.Field]
			input = row.Input != nil
			if d.Column >= 0 && d.Column < len(row.Controls) {
				activate = row.Controls[d.Column].Activate
			}
		}
		action := transferKey(key.String(), d.Confirm != "", input, activate != nil)
		switch action {
		case "close":
			d.close()
			return nil
		case "submit":
			return d.submit()
		case "ignore":
			return nil
		case "next":
			return d.MoveFocus(1, true)
		case "previous":
			return d.MoveFocus(-1, true)
		case "down":
			return d.MoveFocus(1, false)
		case "up":
			return d.MoveFocus(-1, false)
		case "activate":
			return activate()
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
	var targets, checked, names []any
	for _, slot := range others {
		targets = append(targets, slot)
		if d.Destinations[slot] {
			checked = append(checked, slot)
		}
	}
	for _, category := range d.categories {
		names = append(names, category.Name)
	}
	for operation := range d.Sections {
		section := &d.Sections[operation]
		var chosen []any
		for i, category := range d.categories {
			if section.Scope&category.Scope != 0 {
				chosen = append(chosen, i)
			}
		}
		plan := transferControls(operation, lang.NewVector(targets...), lang.NewSet(checked...),
			d.Source, lang.NewVector(names...), lang.NewSet(chosen...), section.Scope == d.all,
			d.workspace.Browser, strings.TrimSpace(section.Filename.Value()) != "", d.Width())
		for seq := lang.Seq(plan); seq != nil; seq = seq.Next() {
			row := seq.First()
			switch ys.Item(row, 0) {
			case "heading":
				rows = append(rows, FormRow{}, FormRow{Text: ys.Item(row, 1).(string)})
			case "filename":
				rows = append(rows, FormRow{Text: "Filename: " + section.Filename.View(), Input: &section.Filename})
			case "button":
				rows = append(rows, FormRow{Controls: []Control{d.transferControl(operation, ys.Item(row, 1))}})
			case "controls":
				var controls []Control
				for items := lang.Seq(ys.Item(row, 2)); items != nil; items = items.Next() {
					controls = append(controls, d.transferControl(operation, items.First()))
				}
				rows = append(rows, d.pack(controls, ys.Int(ys.Item(row, 1)))...)
			}
		}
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

var transferControls = ys.Function("climit.forms", "transfer-controls")

func (d *TransferDialog) transferControl(operation int, spec any) Control {
	control := Control{Label: ys.Item(spec, 0).(string), Padding: ys.Int(ys.Item(spec, 3))}
	if !ys.Item(spec, 4).(bool) {
		return control
	}
	section := &d.Sections[operation]
	action := ys.Item(spec, 1).(string)
	control.Activate = func() Command {
		index := ys.Item(spec, 2)
		switch action {
		case "targets":
			all := len(d.CheckedTargets()) == len(d.targets())
			for _, slot := range d.targets() {
				d.Destinations[slot] = !all
			}
		case "target":
			slot := ys.Int(index)
			d.Destinations[slot] = !d.Destinations[slot]
		case "source":
			d.Source = ys.Int(index)
		case "categories":
			if section.Scope == d.all {
				section.Scope = 0
			} else {
				section.Scope = d.all
			}
		case "category":
			section.Scope ^= d.categories[ys.Int(index)].Scope
		case "submit":
			d.Action, d.Scope = operation, section.Scope
			return d.submit()
		}
		return nil
	}
	return control
}

func (d *TransferDialog) Width() int {
	return max(1, min(84, d.workspace.Width))
}

func (d *TransferDialog) maxHeight() int {
	return max(1, d.workspace.Height-2)
}

var transferWindow = ys.Function("climit.dialogs", "transfer-window")
var transferPointer = ys.Function("climit.dialogs", "transfer-pointer")

type transferViewport struct {
	Rect
	rows              []FormRow
	start, end, limit int
}

func (d *TransferDialog) viewport() transferViewport {
	rows := d.Rows()
	window := transferWindow(d.workspace.Width, d.workspace.Height, d.Width(),
		d.maxHeight(), len(rows), d.Scroll, d.Confirm != "")
	return transferViewport{layoutRect(ys.Item(window, 0)), rows,
		ys.Int(ys.Item(window, 1)), ys.Int(ys.Item(window, 2)), ys.Int(ys.Item(window, 3))}
}

func (d *TransferDialog) View() (Rect, string) {
	v := d.viewport()
	focus := -1
	if d.Confirm == "" {
		focus = d.Field - v.start
	}
	return v.Rect, FormView(v.rows[v.start:v.end], v.W, focus, d.Column)
}

func (d *TransferDialog) Mouse(p event.Pointer) Command {
	if d.Busy {
		return nil
	}
	v := d.viewport()
	step := 0
	switch p.Button {
	case event.WheelDown:
		step = 3
	case event.WheelUp:
		step = -3
	}
	target := transferPointer(p.Kind == event.Wheel && step != 0, step,
		p.Kind == event.Press && p.Button == event.Left, v.Contains(p.X, p.Y),
		p.X-v.X, p.Y-v.Y, v.start, v.end, v.limit, d.Confirm != "")
	if target != nil {
		switch ys.Item(target, 0) {
		case "scroll":
			d.Scroll = ys.Int(ys.Item(target, 1))
		case "close":
			d.close()
		case "row":
			index := ys.Int(ys.Item(target, 1))
			row := v.rows[index]
			if row.Input != nil {
				return d.FocusRow(index, 0, row)
			}
			if column := row.ControlAt(ys.Int(ys.Item(target, 2))); column >= 0 {
				d.FocusRow(index, column, row)
				return row.Controls[column].Activate()
			}
		}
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
