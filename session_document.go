// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"strings"
)

// SessionOutput describes a pane's explicit fields, extra settings and cached output.
type SessionOutput struct {
	Format          string
	Fields          map[string]any
	Extra, Settings any
	Text            *string
}

// EncodeSession preserves definition order and documents the first output.
// The host's YAML encoder handles option values and literal input/output text.
func (d Definition) EncodeSession(s WorkspaceSettings, text, version string, outputs []SessionOutput, dump func(any) ([]byte, error), scalar func(string) string) ([]byte, error) {
	var out strings.Builder
	out.WriteString(d.SessionHeader)
	if version == "" {
		version = "unknown"
	}
	encodedVersion, err := dump(version)
	if err != nil {
		return nil, err
	}
	out.WriteString(d.Title + ": " + string(encodedVersion) + "\n")
	for _, item := range []struct {
		key   string
		value bool
	}{{"layover-options", s.Layover}, {"live", s.Live}, {"mouse", s.Mouse}} {
		if description := d.Descriptions[item.key]; description != "" {
			fmt.Fprintf(&out, "# %s\n", description)
		}
		fmt.Fprintf(&out, "%s: %t\n\n", item.key, item.value)
	}
	fmt.Fprintf(&out, "# Layout choices: %s\nlayout: %s\n", strings.ToLower(strings.Join(d.Layouts, ", ")), s.Layout)

	if s.Split != 0 {
		fmt.Fprintf(&out, "split: %g\n", s.Split)
	}
	if s.OpenFilters != nil {
		encoded, err := dump(*s.OpenFilters)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "open-filters: %s\n", strings.TrimSuffix(string(encoded), "\n"))
	}
	input := scalar(text)
	// A keep-chomped literal may already end with the required blank line.
	if !strings.HasSuffix(input, "\n\n") {
		input += "\n"
	}
	out.WriteString("\ninput: " + input + "outputs:\n")
	for slot, o := range outputs {
		i := slot + 1

		if i > 1 && !strings.HasSuffix(out.String(), "\n\n") {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "  %d:\n", i)
		comment := func(text string) {
			if i == 1 && text != "" {
				if !strings.HasSuffix(out.String(), "\n\n") {
					out.WriteByte('\n')
				}
				out.WriteString("    # " + text + "\n")
			}
		}
		if i == 1 {
			out.WriteString("    # Output format:\n")
			for _, format := range d.Formats {
				out.WriteString("    # - " + format.ID + "\n")
			}
		}
		fmt.Fprintf(&out, "    format: %s\n", o.Format)
		for _, key := range d.SessionFields {
			comment(d.Descriptions[key])
			fmt.Fprintf(&out, "    %s:", key)
			if value := o.Fields[key]; value != nil {
				encoded, err := dump(value)
				if err != nil {
					return nil, err
				}
				out.WriteString(" " + strings.TrimSuffix(string(encoded), "\n"))
			}
			out.WriteByte('\n')
		}
		comment(d.Descriptions["booleans"])
		for _, name := range d.Options {
			if description := d.Descriptions[name]; description != "" {
				comment(description + " (boolean)")
			}
			fmt.Fprintf(&out, "    %s:", name)
			if value := o.Fields[name]; value != nil {
				fmt.Fprintf(&out, " %t", value)
			}
			out.WriteByte('\n')
		}
		writeMapping := func(value any) error {
			data, err := dump(value)
			if err != nil {
				return err
			}
			for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
				out.WriteString("    " + line + "\n")
			}
			return nil
		}
		if o.Extra != nil {
			if err := writeMapping(o.Extra); err != nil {
				return nil, err
			}
		}
		if d.SettingsSection != "" {
			comment(d.Descriptions[d.SettingsSection])
			settings := o.Settings
			if settings == nil {
				settings = map[string]any{}
			}
			if err := writeMapping(map[string]any{d.SettingsSection: settings}); err != nil {
				return nil, err
			}
		}
		if o.Text != nil {
			comment("Latest output for this pane")
			out.WriteString("    output: " + nestedSessionScalar(scalar(*o.Text)))
		}
	}
	return []byte(out.String()), nil
}

func nestedSessionScalar(scalar string) string {
	lines := strings.Split(strings.TrimSuffix(scalar, "\n"), "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = "    " + lines[i]
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
