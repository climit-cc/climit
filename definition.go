// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
	"gopkg.in/yaml.v3"
)

// Format describes a selectable output mode. Its ID is passed to the application.
type Format struct {
	ID      string
	Label   string
	Flag    string
	Args    []string
	Aliases []string
}

// Field describes an application setting with optional explicit choices.
type Field struct {
	Kind        string
	Parent      string
	NullLabel   string `yaml:"null-label"`
	Default     string
	When        map[string]string
	Absent      []string
	DefaultWhen []ConditionalDefault `yaml:"default-when"`

	ID      string
	Choices []string
}

// ConditionalDefault supplies the inherited value when another field matches.
type ConditionalDefault struct {
	OtherThan []string `yaml:"other-than"`
	Field     string
	Equals    string
	Value     string
}

// ToolbarAction describes a browser control and the shortcut it activates.
type ToolbarAction struct {
	Label     string `json:"label"`
	Key       string `json:"key"`
	Icon      string `json:"icon"`
	InputOnly bool   `yaml:"input-only" json:"inputOnly,omitempty"`
}

// SplitRange specifies the fraction of the workspace reserved for content.
type SplitRange struct {
	Min, Default, Max float64
}

func (r SplitRange) Contains(value float64) bool {
	return value >= r.Min && value <= r.Max
}

// Site supplies names for the browser page and its JavaScript bridge.
type Site struct {
	RepositoryURL  string            `yaml:"repository-url" json:"repositoryURL"`
	ReservedKeys   []string          `yaml:"reserved-keys" json:"reservedKeys"`
	ControlKeys    []string          `yaml:"control-keys" json:"controlKeys"`
	HiddenHelpKeys []string          `yaml:"hidden-help-keys" json:"-"`
	Help           string            `json:"-"`
	Environment    map[string]string `json:"-"`
	Language       string            `json:"language"`
	Title          string            `json:"title"`
	TerminalLabel  string            `yaml:"terminal-label" json:"terminalLabel"`
	GuideTitle     string            `yaml:"guide-title" json:"guideTitle"`
	Bridge         string            `json:"bridge"`
}

// CommandConfig describes the CLI arguments used for input and previews.
type CommandConfig struct {
	WidthFlag   string `yaml:"width-flag"`
	Fields      []PanelItem
	OptionsFlag string            `yaml:"options-flag"`
	PluginsKey  string            `yaml:"plugins-key"`
	PluginsFlag string            `yaml:"plugins-flag"`
	FlagAliases map[string]string `yaml:"flag-aliases"`

	ValueFlags   []string `yaml:"value-flags"`
	StartupFlags []string `yaml:"startup-flags"`
	InputFile    string   `yaml:"input-file"`
	FormatLast   bool     `yaml:"format-last"`
}

// Definition describes the initial workspace and its controls.
type Definition struct {
	OptionAliases map[string][]string `yaml:"option-aliases"`
	ToggleArgs    struct {
		On  []string
		Off []string
	} `yaml:"toggle-args"`

	LegacySession       struct{ Path, Settings, Input string } `yaml:"legacy-session"`
	CopyFields          map[string][]string                    `yaml:"copy-fields"`
	PluginShorthands    map[string]map[string]map[string]any   `yaml:"plugin-shorthands"`
	SessionFields       []string                               `yaml:"session-fields"`
	Command             CommandConfig
	SettingsFile        string   `yaml:"settings-file"`
	SessionFile         string   `yaml:"session-file"`
	SessionTemplate     string   `yaml:"session-template"`
	GitExclude          []string `yaml:"git-exclude"`
	PluginTemplate      string   `yaml:"plugin-template"`
	SessionHeader       string   `yaml:"session-header"`
	Descriptions        map[string]string
	Site                Site
	PanelHints          struct{ Output, Browser, Terminal, Close string } `yaml:"panel-hints"`
	Panels              map[string][]PanelItem
	Title               string
	CopySettings        []string `yaml:"copy-settings"`
	Header              []HeaderAction
	Input               string
	Layout              string
	Layover             bool
	Mouse               bool
	Live                bool
	Layouts             []string
	Split               SplitRange
	MaxOutputs          int `yaml:"max-outputs"`
	MaxOutputWidth      int `yaml:"max-output-width"`
	Choices             map[string][]string
	Outputs             []string
	Formats             []Format
	IgnoredKeys         []string `yaml:"ignored-keys"`
	Shortcuts           map[string]string
	Options             []string
	Help                string
	EditDisabledPlugins []string           `yaml:"edit-disabled-plugins"`
	PluginControls      map[string][]Field `yaml:"plugin-controls"`
	Toolbar             []ToolbarAction
}

// DecodeDefinition parses and validates one YAML definition.
var validateDefinition = ys.Function("climit.definition", "validate")

func DecodeDefinition(data []byte) (Definition, error) {
	var d Definition
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return d, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return d, errors.New("expected one TUI definition")
	}
	var formats, plugins, fields []any
	for _, f := range d.Formats {
		formats = append(formats, lang.NewVector(f.ID, f.Label))
	}
	for _, group := range d.PluginControls {
		for _, f := range group {
			plugins = append(plugins, lang.NewVector(f.ID, f.Kind, len(f.Choices)))
		}
	}
	for _, f := range d.Panels["output"] {
		if len(f.Args) != 0 {
			fields = append(fields, lang.NewVector(f.Field, f.Kind, ys.Strings(f.Choices)))
		}
	}
	msg := validateDefinition(d.Title, d.Layout, ys.Strings(d.Outputs), d.MaxOutputWidth,
		d.MaxOutputs, lang.NewVector(d.Split.Min, d.Split.Default, d.Split.Max),
		lang.NewVector(formats...), lang.NewVector(plugins...), ys.Strings(d.CopySettings),
		lang.NewVector(fields...), lang.NewFnFunc1(func(v any) any { return strconv.Quote(v.(string)) }))
	if msg != nil {
		return d, errors.New(msg.(string))
	}
	return d, nil
}

// FieldDefault resolves an inherited choice from the current configuration.
func (d Definition) FieldDefault(group, key string, values map[string]any) string {
	var rules []any
	for _, field := range d.PluginControls[group] {
		if field.ID != key {
			continue
		}
		for _, rule := range field.DefaultWhen {
			var others any
			if rule.OtherThan != nil {
				others = lang.NewSet(ys.Values(rule.OtherThan)...)
			}
			rules = append(rules, lang.NewVector(others, rule.Field, rule.Equals, rule.Value))
		}
		if field.Default != "" {
			rules = append(rules, lang.NewVector(nil, nil, nil, field.Default))
		}
	}
	entries := make([]any, 0, 2*len(values))
	for k, v := range values {
		entries = append(entries, k, fmt.Sprint(v))
	}
	return fieldDefault(lang.NewVector(rules...), lang.NewMap(entries...)).(string)
}

var fieldDefault = ys.Function("climit.settings", "field-default")
var fieldVisible = ys.Function("climit.settings", "visible")

func (d Definition) FieldVisible(group, key string, values map[string]any) bool {
	var absent []string
	var conditions []any
	for _, field := range d.PluginControls[group] {
		if field.ID == key {
			absent = append(absent, field.Absent...)
			for name, want := range field.When {
				conditions = append(conditions, lang.NewVector(name, want))
			}
		}
	}
	present := lang.NewFnFunc1(func(k any) any { _, ok := values[k.(string)]; return ok })
	valueFor := lang.NewFnFunc1(func(k any) any {
		name := k.(string)
		if v, _ := values[name].(string); v != "" {
			return v
		}
		return d.FieldDefault(group, name, values)
	})
	return fieldVisible(ys.Strings(absent), lang.NewVector(conditions...), present, valueFor).(bool)
}

// SettingsKeys lists the fields transferred together for a configured category.
func (d Definition) SettingsKeys(group string) []string {
	keys := slices.Clone(d.CopyFields[group])
	for _, item := range d.Panels["output"] {
		if item.Group != group {
			continue
		}
		if item.Kind == "toggles" {
			keys = append(keys, d.Options...)
		} else {
			if len(item.Flags) > 0 {
				for _, label := range item.Choices {
					if key := item.Flags[label]; key != "" {
						keys = append(keys, key)
					}
				}
			} else {
				keys = append(keys, item.Field)
			}
		}
	}
	return keys
}
