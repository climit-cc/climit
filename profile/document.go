package profile

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tui "github.com/climit-cc/climit"
	"gopkg.in/yaml.v3"
)

func load(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return errors.New("expected one YAML document")
	}
	return nil
}

func (p *Profile) decode(data []byte) (Document, error) {
	var header map[string]yaml.Node
	if err := load(data, &header); err != nil {
		return Document{}, err
	}
	outputs, ok := header["outputs"]
	if !ok {
		return p.legacy(data)
	}
	if outputs.Kind != yaml.MappingNode {
		return Document{}, errors.New("outputs must be a mapping")
	}
	s := Document{SessionDocument: tui.SessionDocument[Output]{WorkspaceSettings: tui.WorkspaceSettings{Layover: p.Layover, Mouse: p.Mouse}}}
	if err := load(data, &s); err != nil {
		return s, err
	}
	for k := range s.Metadata {
		if k != p.Title {
			return s, fmt.Errorf("unknown session field %q", k)
		}
	}
	if s.Metadata == nil {
		s.Metadata = map[string]any{}
	}
	if s.Metadata[p.Title] == nil {
		s.Metadata[p.Title] = "unknown"
	}
	if s.Count == 0 {
		s.Count = len(s.Outputs)
	}
	if s.Count < 1 || s.Count > p.MaxOutputs {
		return s, fmt.Errorf("output-count must be 1-%d", p.MaxOutputs)
	}
	for i := range s.Outputs {
		if i > s.Count && i <= p.MaxOutputs {
			delete(s.Outputs, i)
		}
	}
	if s.Layout == "focus" {
		s.Layout = "grid"
	}
	if !slices.ContainsFunc(p.Layouts, func(l string) bool { return strings.EqualFold(l, s.Layout) }) {
		return s, fmt.Errorf("invalid layout %q", s.Layout)
	}
	if s.Split != 0 && !p.Split.Contains(s.Split) {
		return s, errors.New("invalid split")
	}
	if len(s.Outputs) != s.Count {
		return s, fmt.Errorf("outputs must contain keys 1 through %d", s.Count)
	}
	for j := 0; j < len(outputs.Content); j += 2 {
		i, err := strconv.Atoi(outputs.Content[j].Value)
		if err != nil {
			return s, err
		}
		o, ok := s.Outputs[i]
		if !ok {
			continue
		}
		if i < 1 || i > s.Count {
			return s, fmt.Errorf("invalid output %d", i)
		}
		entry := outputs.Content[j+1]
		named := map[string]bool{}
		for k := 0; k+1 < len(entry.Content); k += 2 {
			named[entry.Content[k].Value] = true
		}
		if o.Fields == nil {
			o.Fields = tui.FieldValues{}
		}
		key, alias := p.SettingsSection, p.SettingsSectionAlias
		if key != "" && alias != "" && named[key] && named[alias] {
			return s, fmt.Errorf("output %d contains both %s and %s", i, alias, key)
		}
		if key != "" && named[key] {
			o.Settings = o.Fields[key]
			delete(o.Fields, key)
		}
		if alias != "" && named[alias] {
			o.Settings = o.Fields[alias]
			delete(o.Fields, alias)
		}
		if v, ok := o.Fields["text"]; ok {
			if named["output"] {
				return s, fmt.Errorf("output %d contains both output and legacy text fields", i)
			}
			if v != nil {
				text, ok := v.(string)
				if !ok {
					return s, errors.New("expected text")
				}
				o.Text = &text
			}
			delete(o.Fields, "text")
		}
		if raw, ok := o.Fields["options"]; ok {
			delete(o.Fields, "options")
			if raw != nil {
				m, ok := raw.(map[string]any)
				if !ok {
					return s, errors.New("options must be a mapping")
				}
				for k, v := range m {
					if named[k] {
						return s, fmt.Errorf("output %d specifies %s both directly and under options", i, k)
					}
					o.Fields[k] = v
				}
			}
		}
		if raw, ok := o.Fields["args"]; ok {
			delete(o.Fields, "args")
			var args []string
			bytes, err := dump(raw)
			if err != nil {
				return s, err
			}
			if err = load(bytes, &args); err != nil {
				return s, err
			}
			// Include the named format so conflicting legacy flags are rejected.
			for _, format := range p.Formats {
				if format.ID == o.Format && format.Flag != "" {
					args = append([]string{format.Flag}, args...)
					break
				}
			}
			old, err := p.parse(args)
			if err != nil {
				return s, fmt.Errorf("output %d: %w", i, err)
			}
			if o.Format == "" {
				o.Format = old.Format
			}
			maps.Copy(old.Fields, o.Fields)
			o.Fields = old.Fields
			if m, ok := old.Settings.(map[string]any); ok {
				switch override := o.Settings.(type) {
				case nil:
					o.Settings = m
				case map[string]any:
					maps.Copy(m, override)
					o.Settings = m
				}
			}
		}
		if o.Format == "" {
			o.Format = p.Formats[0].ID
		}
		if !slices.ContainsFunc(p.Formats, func(f tui.Format) bool { return f.ID == o.Format }) {
			return s, fmt.Errorf("output %d: unknown format %q", i, o.Format)
		}
		switch v := o.Settings.(type) {
		case nil, string:
		case map[string]any:
			if len(v) == 0 {
				o.Settings = nil
			} else if p.ParseSettings != nil {
				b, e := dump(v)
				if e != nil {
					return s, e
				}
				if _, e = p.ParseSettings(string(b)); e != nil {
					return s, e
				}
			}
		default:
			return s, fmt.Errorf("output %d: %s must be a mapping or filename", i, p.SettingsSection)
		}
		if err = p.validate(o); err != nil {
			return s, fmt.Errorf("output %d: %w", i, err)
		}
		s.Outputs[i] = o
	}
	return s, nil
}

func (p *Profile) legacy(data []byte) (Document, error) {
	s := p.fresh()
	s.Outputs = map[int]Output{}
	s.Count = 1
	s.Layout = strings.ToLower(p.Layouts[0])
	s.Input = p.Input
	var v struct {
		Version int
		Layout  any
		Args    []string
		Live    bool
		Split   float64
		Output  string
		Fields  map[string]any `yaml:",inline"`
	}
	if err := load(data, &v); err != nil {
		return s, err
	}
	if v.Version < 0 || v.Version > 2 {
		return s, fmt.Errorf("unsupported session version %d", v.Version)
	}
	switch l := v.Layout.(type) {
	case nil:
	case int:
		if l == 4 && len(p.Layouts) == 4 {
			l = 3
		}
		if l < 0 || l >= len(p.Layouts) {
			return s, errors.New("invalid layout")
		}
		s.Layout = strings.ToLower(p.Layouts[l])
	case string:
		s.Layout = l
	default:
		return s, errors.New("invalid layout")
	}
	o, err := p.parse(v.Args)
	if err != nil {
		return s, err
	}
	if v.Output != "" {
		o.Format = v.Output
	}
	maps.Copy(o.Fields, v.Fields)
	s.Live, s.Split = v.Live, v.Split
	s.Outputs[1] = o
	b, err := dump(s)
	if err != nil {
		return s, err
	}
	return p.decode(b)
}

func scalar(text string) string {
	if !utf8.ValidString(text) {
		return "!!binary " + base64.StdEncoding.EncodeToString([]byte(text)) + "\n"
	}
	n := yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text, Style: yaml.LiteralStyle}
	if strings.ContainsAny(text, "\r\x00") || strings.HasPrefix(text, "\n") {
		n.Style = yaml.DoubleQuotedStyle
	}
	b, _ := dump(&n)
	return string(b)
}

func (p *Profile) encode(s Document) ([]byte, error) {
	outputs := make([]tui.SessionOutput, s.Count)
	for i := range outputs {
		o := s.Outputs[i+1]
		extra := maps.Clone(o.Fields)
		for _, k := range slices.Concat(p.Options, p.SessionFields) {
			delete(extra, k)
		}
		out := tui.SessionOutput{Format: o.Format, Fields: o.Fields, Settings: o.Settings, Text: o.Text}
		if len(extra) > 0 {
			out.Extra = extra
		}
		outputs[i] = out
	}
	version, _ := s.Metadata[p.Title].(string)
	return p.EncodeSession(s.WorkspaceSettings, s.Input, version, outputs, dump, scalar)
}

func (p *Profile) codec() tui.ShareCodec[Document] {
	return tui.ShareCodec[Document]{
		Read: p.decode, Document: p.encode, Input: func(input string) Document { s := p.fresh(); s.Input = input; return s },
		Compact: func(s Document) ([]byte, error) {
			s.Outputs = maps.Clone(s.Outputs)
			for i, o := range s.Outputs {
				o.Text = nil
				if p.SettingsSection != "" && o.Settings != nil {
					o.Fields = cloneMap(o.Fields)
					if o.Fields == nil {
						o.Fields = map[string]any{}
					}
					o.Fields[p.SettingsSection] = o.Settings
				}
				s.Outputs[i] = o
			}
			return dump(s)
		},
		IsSession: func(data []byte) bool {
			var h map[string]any
			if load(data, &h) != nil {
				return false
			}
			_, m := h[p.Title]
			_, in := h["input"]
			_, out := h["outputs"]
			return m || in && out || (h["version"] == 1 || h["version"] == 2) && (h["output"] != nil || h["args"] != nil)
		},
	}
}

func (p *Profile) ShareInput(data []byte, fresh bool, base string) (string, error) {
	if base == "" {
		base = p.Site.ShareBaseURL
	}
	return p.codec().ShareInput(data, fresh, p.Input, base)
}

func (p *Profile) UnshareSession(url string) ([]byte, error) { return p.codec().UnshareSession(url) }
