// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/dustin/go-humanize"
)

type textPickerEntry struct {
	name      string
	directory bool
	size      int64
}

func (e textPickerEntry) sortGroup() int {
	switch {
	case e.directory:
		return 2
	case strings.HasPrefix(e.name, "."):
		return 1
	default:
		return 0
	}
}

type textFilePicker struct {
	directory string
	filters   []string
	entries   []textPickerEntry
	selected  int
	loading   bool
}

type textPickerResult struct {
	picker                *textFilePicker
	directory, selectName string
	entries               []textPickerEntry
	err                   error
}

func (p *textFilePicker) read(directory, selectName string) Command {
	p.loading = true
	filters := p.filters
	return func() any {
		r := textPickerResult{picker: p, directory: directory, selectName: selectName}
		entries, err := os.ReadDir(directory)
		if err != nil {
			r.err = err
			return r
		}
		for _, entry := range entries {
			isDir := entry.IsDir()
			if !isDir && entry.Type()&os.ModeSymlink == 0 && !matchesTextFilter(entry.Name(), filters) {
				continue
			}
			var size int64
			if !isDir {
				info, err := os.Stat(filepath.Join(directory, entry.Name()))
				if err != nil {
					continue
				}
				isDir = info.IsDir()
				if !isDir && (!info.Mode().IsRegular() || !matchesTextFilter(entry.Name(), filters)) {
					continue
				}
				size = info.Size()
			}
			r.entries = append(r.entries, textPickerEntry{entry.Name(), isDir, size})
		}
		sort.SliceStable(r.entries, func(i, j int) bool {
			return r.entries[i].sortGroup() < r.entries[j].sortGroup()
		})
		return r
	}
}

func isFilterPattern(filter string) bool { return strings.ContainsAny(filter, "*?[") }

func matchesTextFilter(name string, filters []string) bool {
	name = strings.ToLower(name)
	return len(filters) == 0 || slices.ContainsFunc(filters, func(filter string) bool {
		filter = strings.ToLower(filter)
		if isFilterPattern(filter) {
			match, _ := path.Match(filter, name)
			return match
		}
		return strings.HasSuffix(name, filter)
	})
}

func (w *Workspace) finishTextPickerRead(r textPickerResult) {
	p := r.picker
	p.loading = false
	w.textFile.message = ""
	if r.err != nil {
		w.textFile.message = r.err.Error()
		return
	}
	p.directory, p.entries, p.selected = r.directory, r.entries, 0
	if i := slices.IndexFunc(p.entries, func(entry textPickerEntry) bool { return entry.name == r.selectName }); i >= 0 {
		p.selected = i
	}
}

func (w *Workspace) textPickerHeight() int { return max(1, min(16, w.Height-7)) }

func (p *textFilePicker) rows(height int) []string {
	if p.loading {
		return []string{"Loading files…"}
	}
	if len(p.entries) == 0 {
		return []string{"No matching files"}
	}
	start := max(0, p.selected-height+1)
	rows := make([]string, 0, height)
	for i := start; i < min(start+height, len(p.entries)); i++ {
		entry := p.entries[i]
		size, name := "", entry.name
		if entry.directory {
			name += string(os.PathSeparator)
		} else {
			size = strings.ReplaceAll(humanize.Bytes(uint64(entry.size)), " ", "")
		}
		prefix := " "
		if i == p.selected {
			prefix = ">"
		}
		rows = append(rows, fmt.Sprintf("%s %7s %s", prefix, size, name))
	}
	return rows
}

func (w *Workspace) handleTextPicker(key string) Command {
	d := w.textFile
	p := d.picker
	if p.loading {
		return nil
	}
	if key != "enter" {
		d.confirm = false
		d.message = ""
	}
	switch key {
	case "up", "k", "ctrl+p":
		p.selected = max(0, p.selected-1)
	case "down", "j", "ctrl+n":
		p.selected = min(max(0, len(p.entries)-1), p.selected+1)
	case "pgup", "K":
		p.selected = max(0, p.selected-w.textPickerHeight())
	case "pgdown", "J":
		p.selected = min(max(0, len(p.entries)-1), p.selected+w.textPickerHeight())
	case "home", "g":
		p.selected = 0
	case "end", "G":
		p.selected = max(0, len(p.entries)-1)
	case "left", "backspace", "h":
		if parent := filepath.Dir(p.directory); parent != p.directory {
			return p.read(parent, filepath.Base(p.directory))
		}
	case "enter", "right", "l":
		if p.selected >= len(p.entries) {
			return nil
		}
		entry := p.entries[p.selected]
		path := filepath.Join(p.directory, entry.name)
		if entry.directory {
			return p.read(path, "")
		}
		if key == "enter" {
			cwd, err := os.Getwd()
			if err == nil {
				path, err = filepath.Rel(cwd, path)
			}
			if err != nil {
				d.message = err.Error()
				return nil
			}
			return w.submitTextPath(path)
		}
	}
	return nil
}
