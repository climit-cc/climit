// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

func CommandPreview(binary, cwd, inputFile string, args []string, input ...string) (string, error) {
	relative, err := filepath.Rel(cwd, binary)
	if err != nil {
		return "", err
	}
	var source any
	if len(input) != 0 {
		if strings.ContainsRune(input[0], 0) {
			return "", errors.New("bash here-strings cannot represent NUL bytes")
		}
		source = input[0]
	}
	result := commandPreview(filepath.ToSlash(relative), ys.Strings(args), inputFile, source)
	return result.(string), nil
}

var commandPreview = ys.Function("climit.commands", "command-preview")
var quoteArgument = ys.Function("climit.commands", "shell-quote")

func shellQuote(text string) string { return quoteArgument(text).(string) }

// SplitInputArgs follows flag parsing boundaries and separates the input source.
func (d Definition) SplitInputArgs(args []string) ([]string, string, error) {
	v := splitInputArgs(ys.Strings(args), lang.NewSet(ys.Values(d.Command.StartupFlags)...),
		lang.NewSet(ys.Values(d.Command.ValueFlags)...), d.Command.WidthFlag)
	if message := ys.Item(v, 2).(string); message != "" {
		return nil, "", errors.New(message)
	}
	var flags []string
	if fs := ys.Item(v, 0); lang.Count(fs) > 0 {
		flags = ys.StringList(fs)
	}
	return flags, ys.Item(v, 1).(string), nil
}

var splitInputArgs = ys.Function("climit.commands", "split-args")
var orderedPreviewArgs = ys.Function("climit.commands", "preview-args")
var ensureFormatArgs = ys.Function("climit.commands", "format-args")

func (d Definition) formatFlags(aliases bool) *lang.Set {
	var flags []any
	for _, f := range d.Formats {
		flags = append(flags, f.Flag)
		if aliases {
			flags = append(flags, ys.Values(f.Aliases)...)
		}
	}
	return lang.NewSet(flags...)
}

func (d Definition) PreviewCommand(binary, cwd string, args []string, input ...string) (string, error) {
	args, _, err := d.SplitInputArgs(args)
	if err != nil {
		return "", err
	}
	// Generated pane arguments start with the output format.
	// Put it last in the displayed command without changing processing args.
	args = ys.StringList(orderedPreviewArgs(ys.Strings(args), d.formatFlags(false), d.Command.FormatLast))
	return CommandPreview(binary, cwd, d.Command.InputFile, args, input...)
}

func (d Definition) FormatArgs(args []string) []string {
	if len(d.Formats) == 0 {
		return args
	}
	v := ensureFormatArgs(ys.Strings(args), d.formatFlags(true), d.Formats[0].Flag)
	if lang.Count(v) == len(args) {
		return args
	}
	return ys.StringList(v)
}
