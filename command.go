// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

func CommandPreview(binary, cwd, inputFile string, args []string, input ...string) (string, error) {
	relative, err := filepath.Rel(cwd, binary)
	if err != nil {
		return "", err
	}
	relative = filepath.ToSlash(relative)
	if !strings.HasPrefix(relative, "../") {
		relative = "./" + relative
	}
	parts := []string{shellQuote(relative)}
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	if len(input) > 0 {
		if strings.ContainsRune(input[0], 0) {
			return "", errors.New("bash here-strings cannot represent NUL bytes")
		}
		text := strings.TrimSuffix(input[0], "\n")
		text = strings.NewReplacer("\\", "\\\\", "'", "\\'", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(text)
		return "<<<$'" + text + "' " + strings.Join(parts, " "), nil
	}
	parts = append(parts, shellQuote(inputFile))
	return strings.Join(parts, " "), nil
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r))
	}) == -1 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// SplitInputArgs follows flag parsing boundaries and separates the input source.
func (d Definition) SplitInputArgs(args []string) ([]string, string, error) {
	var flags []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			args = args[i+1:]
			goto operands
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			args = args[i:]
			goto operands
		}
		flags = append(flags, arg)
		key := strings.TrimLeft(arg, "-")
		name, _, inline := strings.Cut(key, "=")
		if slices.Contains(d.Command.StartupFlags, name) {
			return nil, "", errors.New("session args cannot include TUI startup flags")
		}
		if !inline && (arg == d.Command.WidthFlag || slices.Contains(d.Command.ValueFlags, name)) {
			i++
			if i == len(args) {
				return nil, "", fmt.Errorf("%s requires a value", arg)
			}
			flags = append(flags, args[i])
		}
	}
	return flags, "", nil
operands:
	if len(args) > 1 {
		return nil, "", errors.New("expected at most one input file")
	}
	if len(args) == 1 {
		return flags, args[0], nil
	}
	return flags, "", nil
}

func (d Definition) PreviewCommand(binary, cwd string, args []string, input ...string) (string, error) {
	args, _, err := d.SplitInputArgs(args)
	if err != nil {
		return "", err
	}
	// Generated pane arguments start with the output format.
	// Put it last in the displayed command without changing processing args.
	if d.Command.FormatLast && len(args) > 0 {
		if slices.ContainsFunc(d.Formats, func(f Format) bool { return args[0] == f.Flag }) {
			args = append(append([]string{}, args[1:]...), args[0])
		}
	}
	return CommandPreview(binary, cwd, d.Command.InputFile, args, input...)
}

func (d Definition) FormatArgs(args []string) []string {
	for _, arg := range args {
		for _, format := range d.Formats {
			if arg == format.Flag || slices.Contains(format.Aliases, arg) {
				return args
			}
		}
	}
	if len(d.Formats) == 0 || d.Formats[0].Flag == "" {
		return args
	}
	return append([]string{d.Formats[0].Flag}, args...)
}
