// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"strings"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

// SessionOutput describes a pane's explicit fields, extra settings and cached output.
type SessionOutput struct {
	Format         string
	Fields         map[string]any
	Extra, Plugins any
	Text           *string
}

var encodeSession = ys.Function("climit.session", "encode")

// EncodeSession preserves definition order and documents the first output.
// The host's YAML encoder handles option values and literal input/output text.
func (d Definition) EncodeSession(s WorkspaceSettings, text, version string, outputs []SessionOutput, dump func(any) ([]byte, error), scalar func(string) string) ([]byte, error) {
	if version == "" {
		version = "unknown"
	}
	encodedVersion, err := dump(version)
	if err != nil {
		return nil, err
	}
	input := scalar(text)
	formats := make([]any, len(d.Formats))
	for i, f := range d.Formats {
		formats[i] = f.ID
	}
	toggle := func(k string, v bool) any { return lang.NewVector(k, d.Descriptions[k], v) }
	toggles := lang.NewVector(toggle("layover-options", s.Layover), toggle("live", s.Live), toggle("mouse", s.Mouse))
	split := ""
	if s.Split != 0 {
		split = fmt.Sprintf("%g", s.Split)
	}
	panes := make([]any, len(outputs))
	for i, o := range outputs {
		entries := make([]any, 0, len(d.Options)+len(d.SessionFields)+1)
		for _, key := range d.SessionFields {
			val := ""
			if v := o.Fields[key]; v != nil {
				b, err := dump(v)
				if err != nil {
					return nil, err
				}
				val = " " + strings.TrimSuffix(string(b), "\n")
			}
			entries = append(entries, lang.NewVector(key, d.Descriptions[key], val))
		}
		entries = append(entries, lang.NewVector(nil, d.Descriptions["booleans"], nil))
		for _, key := range d.Options {
			val, desc := "", d.Descriptions[key]
			if desc != "" {
				desc += " (boolean)"
			}
			if v := o.Fields[key]; v != nil {
				val = fmt.Sprintf(" %t", v)
			}
			entries = append(entries, lang.NewVector(key, desc, val))
		}
		var extra, plugins, cached any
		if o.Extra != nil {
			b, err := dump(o.Extra)
			if err != nil {
				return nil, err
			}
			extra = string(b)
		}
		if d.PluginControls != nil {
			value := o.Plugins
			if value == nil {
				value = map[string]any{}
			}
			b, err := dump(map[string]any{"plugins": value})
			if err != nil {
				return nil, err
			}
			plugins = string(b)
		}
		if o.Text != nil {
			cached = scalar(*o.Text)
		}
		panes[i] = lang.NewVector(o.Format, lang.NewVector(entries...), extra, plugins, cached)
	}
	result := encodeSession(d.SessionHeader, d.Title, string(encodedVersion), toggles,
		strings.ToLower(strings.Join(d.Layouts, ", ")), s.Layout, split, input,
		lang.NewVector(panes...), lang.NewVector(formats...), d.Descriptions["plugins"])
	return []byte(result.(string)), nil
}
