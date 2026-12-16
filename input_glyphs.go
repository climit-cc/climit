// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

type inputIconMode int

const (
	autoInputIcons inputIconMode = iota
	asciiInputIcons
	unicodeInputIcons
)

var inputIconLabels = []string{"Auto", "ASCII", "Unicode"}
var inputGlyphs = [...]rune{'↶', '↷', '×'}

func (w *Workspace) setInputIcons(mode inputIconMode) Command {
	w.inputIcons = mode
	if w.saveInputIcons != nil {
		if err := w.saveInputIcons(strings.ToLower(inputIconLabels[mode])); err != nil {
			return w.Notice.Show("Could not save input icons: " + err.Error())
		}
	}
	return nil
}

func (w *Workspace) loadInputIcons(value string) {
	value = strings.TrimSpace(value)
	index := slices.IndexFunc(inputIconLabels, func(label string) bool {
		return strings.EqualFold(label, value)
	})
	w.inputIcons = inputIconMode(max(0, index))
}

func (w *Workspace) useInputIconsFile(path string) {
	data, _ := os.ReadFile(path)
	w.loadInputIcons(string(data))
	w.saveInputIcons = func(value string) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		return SaveFile(path, []byte(value+"\n"))
	}
}

func (w *Workspace) loadTerminalInputIcons() {
	dir, err := os.UserConfigDir()
	if err != nil {
		w.saveInputIcons = func(string) error { return err }
		return
	}
	w.useInputIconsFile(filepath.Join(dir, "climit", "input-icons"))
}

type inputGlyphProbe struct {
	covered [len(inputGlyphs)]bool
	enable  func()
	auto    func() bool
	queried bool
}

func (w *Workspace) useDetectedInputGlyphs() { w.inputGlyphsAvailable = true }

func (w *Workspace) probeInputGlyphs() bool {
	return w.inputIcons == autoInputIcons
}

func (p *inputGlyphProbe) query() tea.Cmd {
	if p == nil || p.queried || !p.auto() {
		return nil
	}
	p.queried = true
	return tea.Raw(inputGlyphQuery())
}

// Query the terminal without waiting before displaying the ASCII controls.
func inputGlyphQuery() string {
	const mintty = "\x1b]7771;?;%d;%d;%d\x07"
	query := fmt.Sprintf(mintty, inputGlyphs[0], inputGlyphs[1], inputGlyphs[2])
	for _, glyph := range inputGlyphs {
		query += fmt.Sprintf("\x1b_25a1;q;cp=%X\x1b\\", glyph)
	}
	return query
}

func (p *inputGlyphProbe) handle(msg any) bool {
	switch v := msg.(type) {
	case uv.UnknownOscEvent:
		value := strings.TrimRight(string(v), "\x1b\\\x07\x9c")
		codes, ok := strings.CutPrefix(value, "\x1b]7771;!;")
		if !ok {
			return false
		}
		for code := range strings.SplitSeq(codes, ";") {
			p.mark(code, 10)
		}
	case uv.UnknownApcEvent:
		value := strings.TrimRight(string(v), "\x1b\\\x9c")
		value, ok := strings.CutPrefix(value, "\x1b_25a1;q;cp=")
		if !ok {
			return false
		}
		code, status, _ := strings.Cut(value, ";status=")
		sources := strings.Split(status, ",")
		if slices.Contains(sources, "system") || slices.Contains(sources, "glossary") {
			p.mark(code, 16)
		}
	default:
		return false
	}
	if !slices.Contains(p.covered[:], false) {
		p.enable()
	}
	return true
}

func (p *inputGlyphProbe) mark(code string, base int) {
	point, err := strconv.ParseUint(code, base, 32)
	if err != nil {
		return
	}
	for i, glyph := range inputGlyphs {
		if point == uint64(glyph) {
			p.covered[i] = true
		}
	}
}
