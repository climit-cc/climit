// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/event"
	"github.com/yaml/bubbles/v2/textinput"
)

const (
	menuAbout = iota
	menuOptions
	menuShortcuts
	menuOpen
	menuSave
	menuSaveTo
	menuCommand
	menuShare
	menuBrowser
)

var mainMenuItems = []string{
	"About", "Options", "Shortcuts", "Open", "Save", "Save to", "Show CLI cmd",
	"Share URL", "Browser view",
}

// TaskMenuItem describes an action and its available shortcut.
type TaskMenuItem struct {
	Label    string `json:"label"`
	Shortcut string `json:"shortcut,omitempty"`
	id       int
}

type openedTextFile struct {
	path, baseline string
}

type textFileDialog struct {
	action, text, path, message string
	field, filters              FieldInput
	focus                       int
	picker                      *textFilePicker
	confirm, busy               bool
}

type textFileResult struct {
	action, path, text string
	err                error
}

func (w *Workspace) menuColumn() int {
	column := 0
	w.Definition.header(w.Browser, func(x int, _, action string) {
		if action == "main-menu" {
			column = x
		}
	})
	return column
}

func (w *Workspace) openMainMenu() Command {
	if w.Browser && w.Host != nil && w.Host.OpenTextMenu != nil {
		w.Host.OpenTextMenu()
		return nil
	}
	w.Menu, w.Choice = "main", 0
	return nil
}

func (w *Workspace) mainMenuView() MenuView {
	width := min(w.Width, 28)
	items := w.taskMenuItems()
	choices := make([]string, len(items))
	disabled := make([]bool, len(items))
	for i, item := range items {
		choices[i] = withShortcut(item.Label, item.Shortcut)
		disabled[i] = item.id == menuSave && w.openedText.path == ""
	}
	return MenuView{
		Rect:    Rect{X: max(0, min(w.menuColumn(), w.Width-width)), Y: 1, W: width, H: min(len(choices)+2, max(0, w.Height-1))},
		Choices: choices, Selected: w.Choice,
		Disabled: disabled,
	}
}

func (w *Workspace) taskMenuItems() []TaskMenuItem {
	var items []TaskMenuItem
	if w.Bindings.EncodeSession != nil && w.Bindings.ShareSession != nil {
		header := w.Definition.HeaderActions(w.Browser)
		if slices.ContainsFunc(header, func(action HeaderAction) bool { return action.Action == "share" }) {
			items = append(items, TaskMenuItem{Label: mainMenuItems[menuShare], id: menuShare})
		}
		if !w.Browser && slices.ContainsFunc(header, func(action HeaderAction) bool { return action.Action == "web" }) {
			items = append(items, TaskMenuItem{Label: mainMenuItems[menuBrowser], id: menuBrowser})
		}
	}
	var standard [menuShare]TaskMenuItem
	for i, label := range mainMenuItems[:menuShare] {
		standard[i] = TaskMenuItem{Label: label, id: i}
	}
	standard[menuShortcuts].Shortcut = w.shortcutHint("help")
	if w.WorkspaceFocus != "output" {
		standard[menuOpen].Shortcut = "Ctrl-O"
	} else if !w.Definition.hasOutputOptions() {
		standard[menuOptions].Shortcut = w.shortcutHint("config")
	}
	if !w.Browser {
		save := menuSaveTo
		if w.WorkspaceFocus != "output" && w.openedText.path != "" {
			save = menuSave
		}
		standard[save].Shortcut = "Ctrl-S"
	}
	return append(items, standard[:]...)
}

func (w *Workspace) mainMenuKey(key string) Command {
	switch key {
	case "esc":
		w.Menu = ""
		w.restoreTextPane()
	case "up", "down", "tab", "shift+tab":
		items := w.taskMenuItems()
		step := 1
		if key == "up" || key == "shift+tab" {
			step = -1
		}
		for {
			w.Choice = (w.Choice + step + len(items)) % len(items)
			if items[w.Choice].id != menuSave || w.openedText.path != "" {
				break
			}
		}
	case "enter", "space":
		items := w.taskMenuItems()
		return w.chooseMainMenu(items[w.Choice].id)
	}
	return nil
}

func (w *Workspace) chooseMainMenu(i int) Command {
	if i == menuSave && w.openedText.path == "" {
		return nil
	}
	w.Menu = ""
	w.restoreTextPane()
	if i >= menuOpen && i <= menuSaveTo && w.textSaving {
		return w.Notice.Show("Save in progress")
	}
	switch i {
	case menuShare:
		return w.action("share")
	case menuBrowser:
		return w.action("web")
	case menuAbout:
		return w.action("about")
	case menuOptions:
		return w.action("config")
	case menuShortcuts:
		return w.action("help")
	case menuOpen:
		return w.startTextFile("Open", "")
	case menuSave:
		return w.runTextFile("Save", w.openedText.path, w.Input.Value(), true)
	case menuSaveTo:
		_, text := w.textPane()
		return w.startTextFile("Save to", text)
	case menuCommand:
		return w.action("command")
	}
	return nil
}

func (w *Workspace) saveFocusedText() Command {
	if w.Browser && w.Host != nil && w.Host.SaveFocusedText != nil {
		w.Host.SaveFocusedText()
		return nil
	}
	if w.WorkspaceFocus != "output" && w.openedText.path != "" {
		return w.chooseMainMenu(menuSave)
	}
	return w.chooseMainMenu(menuSaveTo)
}

func (w *Workspace) restoreTextPane() {
	if w.WorkspaceFocus == "output" && w.Active < w.Settings.Count {
		w.SetFocus(Focus{Kind: "output", Slot: w.Active})
	} else {
		w.SetFocus(Focus{Kind: "input"})
	}
}

func (w *Workspace) textPane() (string, string) {
	if w.WorkspaceFocus == "output" && w.Active < w.Settings.Count {
		return fmt.Sprintf("output-%d.txt", w.Active+1), w.Panes[w.Active].Raw
	}
	return "input.txt", w.Input.Value()
}

func (w *Workspace) textFileDirty() bool {
	return w.openedText.path != "" && w.Input.Value() != w.openedText.baseline
}

const (
	openPath = iota
	openSubmit
	openCancel
	openBrowse
	openFilters
	openClearFilters
	openDefaultFilters
	openControls
	textFileBack = openControls
	textFileOK   = openControls + 1
)

const openFilterLabel = "Browse filters: "

var openButtons = [...]string{"[Open]", "[Cancel]"}
var filterButtons = [...]string{"[Clear filters]", "[Default filters]"}
var saveButtons = [...]string{"[OK]", "[Cancel]"}

var restoreMenuBackground = ansi.Style{}.BackgroundColor(menuBackground).String()

var dialogStyleResets = strings.NewReplacer(
	ansi.ResetStyle, ansi.ResetStyle+restoreMenuBackground,
	"\x1b[0m", "\x1b[0m"+restoreMenuBackground,
	"\x1b[49m", restoreMenuBackground,
)

func normalizeOpenFilters(value string) string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || r == ','
	})
	var extensions []string
	for _, filter := range fields {
		if filter == "." {
			continue
		}
		if !isFilterPattern(filter) && !strings.HasPrefix(filter, ".") {
			filter = "." + filter
		}
		extensions = append(extensions, filter)
	}
	return strings.Join(extensions, " ")
}

func (w *Workspace) defaultOpenFilters() string {
	return normalizeOpenFilters(strings.Join(w.Definition.OpenFilters, " "))
}

const browseButton = "[Browse files]"

func newTextFileField() FieldInput {
	field := NewFieldInput()
	styles := field.Styles()
	for _, state := range []*textinput.StyleState{&styles.Focused, &styles.Blurred} {
		state.Text = state.Text.Background(ansi.IndexedColor(0))
		state.Placeholder = state.Placeholder.Background(ansi.IndexedColor(0))
		state.Suggestion = state.Suggestion.Background(ansi.IndexedColor(0))
	}
	field.SetStyles(styles)
	return field
}

func (w *Workspace) startTextFile(action, text string) Command {
	d := &textFileDialog{action: action, text: text, field: newTextFileField()}
	w.textFile = d
	d.field.Placeholder = "File path"
	d.field.SetWidth(max(1, min(64, w.Width-8)))
	if action == "Open" {
		d.field.SetWidth(max(1, min(72, w.Width-2)-DisplayWidth("Open file: ")-3))
		d.field.SetValue(w.openedText.path)
		d.field.CursorEnd()
		d.filters = newTextFileField()
		d.filters.Placeholder = "All files"
		defaults := w.defaultOpenFilters()
		if saved := w.Settings.OpenFilters; saved != nil {
			defaults = normalizeOpenFilters(*saved)
		}
		d.filters.SetValue(defaults)
		d.filters.CursorEnd()
		d.filters.SetWidth(max(1, min(72, w.Width-2)-DisplayWidth(openFilterLabel)-3))
		return d.focusOpen(openBrowse)
	}
	return d.field.Focus()
}

func (d *textFileDialog) focusOpen(target int) Command {
	if d.focus == openFilters && target != openFilters {
		value := normalizeOpenFilters(d.filters.Value())
		if value != d.filters.Value() {
			d.filters.SetValue(value)
			d.filters.CursorEnd()
		}
	}
	d.focus = target
	d.field.Blur()
	d.filters.Blur()
	switch target {
	case openPath:
		return d.field.Focus()
	case openFilters:
		return d.filters.Focus()
	default:
		return nil
	}
}

func (w *Workspace) browseTextFiles() Command {
	d := w.textFile
	dir, err := os.Getwd()
	if err != nil {
		d.message = err.Error()
		return nil
	}
	d.picker = &textFilePicker{directory: dir, filters: strings.Fields(normalizeOpenFilters(d.filters.Value()))}
	d.message = ""
	return d.picker.read(dir, "")
}

func (w *Workspace) saveOpenFilters() bool {
	d := w.textFile
	value := normalizeOpenFilters(d.filters.Value())
	if value != d.filters.Value() {
		d.filters.SetValue(value)
		d.filters.CursorEnd()
	}
	previous := w.Settings.OpenFilters
	var next *string
	if value != w.defaultOpenFilters() {
		next = &value
	}
	if previous == nil && next == nil || previous != nil && next != nil && *previous == *next {
		return true
	}
	w.Settings.OpenFilters = next
	if err := w.saveSettings(); err != nil {
		w.Settings.OpenFilters = previous
		d.message = err.Error()
		return false
	}
	d.message = ""
	return true
}

func (w *Workspace) activateOpen() Command {
	switch w.textFile.focus {
	case openClearFilters:
		w.textFile.filters.SetValue("")
		w.saveOpenFilters()
		return w.textFile.focusOpen(openFilters)
	case openDefaultFilters:
		w.textFile.filters.SetValue(w.defaultOpenFilters())
		w.saveOpenFilters()
		return w.textFile.focusOpen(openFilters)
	case openBrowse, openFilters:
		if w.saveOpenFilters() {
			return w.browseTextFiles()
		}
	case openCancel:
		if w.saveOpenFilters() {
			w.textFile = nil
		}
	default:
		if w.saveOpenFilters() {
			return w.submitTextFile()
		}
	}
	return nil
}

func (w *Workspace) textFileButton(label string, id int, focused bool) string {
	hovered := w.hover == (Focus{Kind: "text-file-button", Slot: id})
	return button(label, focused || hovered, hovered)
}

func (w *Workspace) textFileView() *Overlay {
	d := w.textFile
	width := max(3, min(74, w.Width))
	var lines []string
	if d.picker != nil {
		lines = []string{d.action, d.picker.directory}
		lines = append(lines, d.picker.rows(w.textPickerHeight())...)
		lines = append(lines, Clip(d.message, width, "…"), w.textFileButton("[Back]", textFileBack, false)+"  ↑/↓ select  Enter open  ← parent")
	} else if d.action == "Open" {
		buttons := make([]string, len(openButtons))
		for i, label := range openButtons {
			buttons[i] = w.textFileButton(label, openSubmit+i, d.focus == openSubmit+i)
		}
		lines = []string{
			w.textFileButton(browseButton, openBrowse, d.focus == openBrowse), "",
			openFilterLabel + d.filters.View(), "",
			w.textFileButton(filterButtons[0], openClearFilters, d.focus == openClearFilters) + " " +
				w.textFileButton(filterButtons[1], openDefaultFilters, d.focus == openDefaultFilters), "",
			"  or", "", "Open file: " + d.field.View(), "", strings.Join(buttons, " "),
		}
		if d.message != "" {
			lines = append(lines, Clip(d.message, width, "…"))
		}
	} else {
		lines = []string{d.action, d.field.View(), Clip(d.message, width, "…"),
			w.textFileButton(saveButtons[0], textFileOK, false) + " " +
				w.textFileButton(saveButtons[1], openCancel, false) + "  Tab: complete path"}
	}
	height := len(lines) + 2
	r := Rect{X: max(0, (w.Width-width)/2), Y: max(0, (w.Height-height)/2), W: width, H: height}
	for i := range lines {
		lines[i] = MenuLine(dialogStyleResets.Replace(lines[i]), width-2)
	}
	return &Overlay{Rect: r, Body: BorderedPanel(r, true, lines[0], strings.Join(lines[1:], "\n"))}
}

func (w *Workspace) textFileInterior() Rect {
	box := w.textFileView().Rect
	return Rect{X: box.X + 1, Y: box.Y + 1, W: box.W - 2, H: box.H - 2}
}

func (w *Workspace) textFileButtonAt(v event.Pointer, r Rect) (int, bool) {
	d := w.textFile
	if d.busy || !r.Contains(v.X, v.Y) {
		return 0, false
	}
	x, y := v.X-r.X, v.Y-r.Y
	if d.picker != nil {
		return textFileBack, y == r.H-1 && x < len("[Back]")
	}
	if d.action == "Open" {
		switch y {
		case 0:
			return openBrowse, x < DisplayWidth(browseButton)
		case 4:
			return textFileButtonInRow(x, openClearFilters, filterButtons[:])
		case 10:
			return textFileButtonInRow(x, openSubmit, openButtons[:])
		}
	} else if y == 3 {
		if x < len(saveButtons[0]) {
			return textFileOK, true
		}
		if x > len(saveButtons[0]) && x <= len(saveButtons[0])+len(saveButtons[1]) {
			return openCancel, true
		}
	}
	return 0, false
}

func textFileButtonInRow(x, first int, labels []string) (int, bool) {
	for i, label := range labels {
		width := DisplayWidth(label)
		if x >= 0 && x < width {
			return first + i, true
		}
		x -= width + 1
	}
	return 0, false
}

func (w *Workspace) clickTextFile(v event.Pointer) Command {
	d := w.textFile
	if v.Kind != event.Press || v.Button != event.Left || d.busy {
		return nil
	}
	r := w.textFileInterior()
	if id, ok := w.textFileButtonAt(v, r); ok {
		switch {
		case id == textFileBack:
			d.picker = nil
			return d.focusOpen(openBrowse)
		case d.action == "Open":
			d.focusOpen(id)
			return w.activateOpen()
		case id == textFileOK:
			return w.submitTextFile()
		default:
			w.textFile = nil
		}
	} else if d.action == "Open" && d.picker == nil && r.Contains(v.X, v.Y) {
		switch v.Y - r.Y {
		case 2:
			return d.focusOpen(openFilters)
		case 8:
			return d.focusOpen(openPath)
		}
	}
	return nil
}

func (w *Workspace) handleTextFile(msg any) Command {
	d := w.textFile
	if d.busy {
		return nil
	}
	if d.picker != nil {
		if key, ok := msg.(event.Key); ok && key.String() == "esc" {
			d.picker = nil
			return d.focusOpen(openBrowse)
		}
		if key, ok := msg.(event.Key); ok {
			return w.handleTextPicker(key.String())
		}
		return nil
	}
	if d.action == "Open" {
		return w.handleOpenForm(msg)
	}
	if key, ok := msg.(event.Key); ok {
		switch key.String() {
		case "esc":
			w.textFile = nil
			return nil
		case "enter":
			return w.submitTextFile()
		case "tab":
			path := d.field.Value()
			dir, prefix := filepath.Split(path)
			if prefix == "" {
				return nil
			}
			if dir == "" {
				dir = "."
			}
			entries, err := os.ReadDir(dir)
			if err == nil {
				var match string
				for _, entry := range entries {
					if strings.HasPrefix(entry.Name(), prefix) {
						if match != "" {
							return nil
						}
						match = entry.Name()
						if entry.IsDir() {
							match += string(os.PathSeparator)
						}
					}
				}
				if match != "" {
					d.field.SetValue(filepath.Join(dir, strings.TrimSuffix(match, string(os.PathSeparator))))
					if strings.HasSuffix(match, string(os.PathSeparator)) {
						d.field.SetValue(d.field.Value() + string(os.PathSeparator))
					}
					d.field.CursorEnd()
				}
			}
			return nil
		}
	}
	return d.field.Handle(msg)
}

func (w *Workspace) handleOpenForm(msg any) Command {
	d := w.textFile
	if key, ok := msg.(event.Key); ok {
		switch key.String() {
		case "esc":
			d.focus = openCancel
			return w.activateOpen()
		case "tab":
			return d.focusOpen((d.focus + 1) % openControls)
		case "shift+tab":
			return d.focusOpen((d.focus + openControls - 1) % openControls)
		case "enter":
			return w.activateOpen()
		case "space":
			if d.focus != openPath && d.focus != openFilters {
				return w.activateOpen()
			}
		}
	}
	switch d.focus {
	case openPath:
		return d.field.Handle(msg)
	case openFilters:
		return d.filters.Handle(msg)
	default:
		return nil
	}
}

func (w *Workspace) submitTextFile() Command {
	d := w.textFile
	value := d.field.Value()
	if strings.TrimSpace(value) == "" {
		d.message = "Enter a file path."
		return nil
	}
	return w.submitTextPath(value)
}

func (w *Workspace) submitTextPath(path string) Command {
	d := w.textFile
	_, statErr := os.Stat(path)
	confirm := d.confirm && d.path == path
	if !confirm && (d.action == "Open" && w.textFileDirty() || d.action == "Save to" && statErr == nil) {
		d.confirm, d.path = true, path
		d.message = "Press Enter again to confirm, or Esc to cancel."
		return nil
	}
	return w.runTextFile(d.action, path, d.text, confirm)
}

func (w *Workspace) runTextFile(action, path, text string, replace bool) Command {
	if w.textFile != nil {
		w.textFile.busy = true
	}
	if action == "Save" {
		w.textSaving = true
	}
	return func() any {
		r := textFileResult{action: action, path: path, text: text}
		if action == "Open" {
			info, err := os.Stat(path)
			r.err = err
			if err == nil && !info.Mode().IsRegular() {
				r.err = errors.New("select a regular file")
			}
			if r.err == nil {
				data, err := os.ReadFile(path)
				r.text, r.err = string(data), err
			}
		} else {
			r.err = writeTextFile(path, text, replace, action == "Save")
		}
		return r
	}
}

func writeTextFile(path, text string, replace, requireExisting bool) error {
	if replace {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			info, err := os.Stat(resolved)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return errors.New("select a regular file")
			}
			return saveFileMode(resolved, []byte(text), info.Mode().Perm())
		}
		if requireExisting || !os.IsNotExist(err) {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func (w *Workspace) finishTextFile(r textFileResult) Command {
	if r.action == "Save" {
		w.textSaving = false
	}
	if r.err != nil {
		if w.textFile != nil {
			w.textFile.busy, w.textFile.confirm, w.textFile.message = false, false, r.err.Error()
		}
		return w.Notice.Show(r.err.Error())
	}
	w.textFile = nil
	switch r.action {
	case "Open":
		w.Input.SetValue(r.text)
		w.openedText = openedTextFile{r.path, w.Input.Value()}
		w.SetFocus(Focus{Kind: "input"})
		w.Input.GotoTop()
		return Batch(w.changed(), w.Notice.Show("Opened "+filepath.Base(r.path)))
	case "Save":
		if w.openedText.path == r.path {
			w.openedText.baseline = r.text
		}
	}
	return w.Notice.Show("Saved " + filepath.Base(r.path))
}

func (w *Workspace) browserTextOpened(payload string) Command {
	var file struct{ Name, Text string }
	if err := json.Unmarshal([]byte(payload), &file); err != nil {
		return w.Notice.Show(err.Error())
	}
	return w.finishTextFile(textFileResult{action: "Open", path: file.Name, text: file.Text})
}

func (w *Workspace) browserTextWrite(action string) Command {
	if w.Host.WriteText == nil {
		return nil
	}
	name, text := w.textPane()
	if action == "Save" {
		name, text = w.openedText.path, w.Input.Value()
	}
	return func() any {
		written, err := w.Host.WriteText(action, name, text)
		if !written && err == nil {
			return nil
		}
		return textFileResult{action: action, path: name, text: text, err: err}
	}
}
