// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"slices"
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
	ShareBaseURL   string            `yaml:"share-base-url" json:"-"`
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
	BrowserPrefix       []string `yaml:"browser-prefix-args"`
	BrowserSuffix       []string `yaml:"browser-suffix-args"`
	WidthFlag           string   `yaml:"width-flag"`
	Fields              []PanelItem
	OptionsFlag         string            `yaml:"options-flag"`
	SettingsArgumentKey string            `yaml:"settings-argument-key"`
	SettingsFlag        string            `yaml:"settings-flag"`
	FlagAliases         map[string]string `yaml:"flag-aliases"`

	ValueFlags   []string `yaml:"value-flags"`
	StartupFlags []string `yaml:"startup-flags"`
	InputFile    string   `yaml:"input-file"`
	FormatLast   bool     `yaml:"format-last"`
}

// Definition describes the initial workspace and its controls.
type Definition struct {
	StatusHint           *string             `yaml:"status-hint"`
	SettingsChoices      []SettingsChoice    `yaml:"settings-choices"`
	SettingsSection      string              `yaml:"settings-section"`
	SettingsSectionAlias string              `yaml:"settings-section-alias"`
	SettingsImportKey    string              `yaml:"settings-import-key"`
	SettingsDisableKey   string              `yaml:"settings-disable-key"`
	OptionAliases        map[string][]string `yaml:"option-aliases"`
	ToggleArgs           struct {
		On  []string
		Off []string
	} `yaml:"toggle-args"`

	LegacySession        struct{ Path, Settings, Input string } `yaml:"legacy-session"`
	CopyFields           map[string][]string                    `yaml:"copy-fields"`
	SettingsShorthands   map[string]map[string]map[string]any   `yaml:"settings-shorthands"`
	SessionFields        []string                               `yaml:"session-fields"`
	Command              CommandConfig
	SettingsFile         string   `yaml:"settings-file"`
	SessionFile          string   `yaml:"session-file"`
	SessionTemplate      string   `yaml:"session-template"`
	GitExclude           []string `yaml:"git-exclude"`
	SettingsTemplate     string   `yaml:"settings-template"`
	SessionHeader        string   `yaml:"session-header"`
	Descriptions         map[string]string
	Site                 Site
	PanelHints           struct{ Output, Browser, Terminal, Close string } `yaml:"panel-hints"`
	Panels               map[string][]PanelItem
	Title                string
	About                string
	CopySettings         []string `yaml:"copy-settings"`
	Header               []HeaderAction
	Input                string
	OpenFilters          []string `yaml:"open-filters"`
	Layout               string
	Layover              bool
	Mouse                bool
	Live                 bool
	Layouts              []string
	Split                SplitRange
	MaxOutputs           int `yaml:"max-outputs"`
	MaxOutputWidth       int `yaml:"max-output-width"`
	Choices              map[string][]string
	Outputs              []string
	Formats              []Format
	IgnoredKeys          []string `yaml:"ignored-keys"`
	Shortcuts            map[string]string
	Options              []string
	Help                 string
	EditDisabledSettings []string           `yaml:"edit-disabled-settings"`
	SettingsControls     map[string][]Field `yaml:"settings-controls"`
	Toolbar              []ToolbarAction
}

// DecodeDefinition parses and validates one YAML definition.
func DecodeDefinition(data []byte) (Definition, error) {
	d, err := decodeDefinitionDocument(data)
	if err != nil {
		return d, err
	}
	if d.Title == "" || d.Layout == "" || len(d.Outputs) == 0 {
		return d, errors.New("TUI definition requires a title, layout, and output")
	}
	if d.MaxOutputWidth < 0 {
		return d, errors.New("max-output-width cannot be negative")
	}
	if d.MaxOutputs < len(d.Outputs) {
		return d, errors.New("max-outputs must accommodate the initial outputs")
	}
	if !(d.Split.Min > 0 && d.Split.Max < 1 && d.Split.Contains(d.Split.Default)) {
		return d, errors.New("split must have 0 < min <= default <= max < 1")
	}
	ids := map[string]bool{}
	for _, format := range d.Formats {
		if format.ID == "" || format.Label == "" || ids[format.ID] {
			return d, fmt.Errorf("invalid or duplicate TUI format %q", format.ID)
		}
		ids[format.ID] = true
	}
	for _, id := range d.Outputs {
		if !ids[id] {
			return d, fmt.Errorf("unknown initial output format %q", id)
		}
	}
	if d.SettingsSection == "" && (len(d.SettingsChoices) != 0 ||
		len(d.SettingsControls) != 0 || d.Command.SettingsFlag != "") {
		return d, errors.New("configured section controls and arguments require settings.section")
	}
	if d.SettingsSection != "" && d.SettingsSection == d.SettingsSectionAlias {
		return d, errors.New("settings.section-alias must differ from settings.section")
	}
	for _, group := range d.SettingsControls {
		for _, field := range group {
			if field.Kind == "mapping-choice" && len(field.Choices) < 2 {
				return d, fmt.Errorf("%s requires a default and at least one explicit choice", field.ID)
			}
		}
	}
	if len(d.CopySettings) > 64 {
		return d, errors.New("copy-settings accepts at most 64 categories")
	}
	groups := map[string]bool{}
	for _, name := range d.CopySettings {
		if name == "" || groups[name] {
			return d, fmt.Errorf("empty or duplicate copy-settings category %q", name)
		}
		groups[name] = true
	}
	fields := map[string]bool{}
	for _, field := range d.Panels["output"] {
		if len(field.Args) == 0 {
			continue
		}
		if field.Field == "" || fields[field.Field] || (len(field.Choices) < 2 && field.Kind != "text") {
			return d, fmt.Errorf("invalid or duplicate output choice field %q", field.Field)
		}
		fields[field.Field] = true
		seen := map[string]bool{}
		for _, choice := range field.Choices {
			if choice == "" || seen[choice] {
				return d, fmt.Errorf("invalid or duplicate %s choice %q", field.Field, choice)
			}
			seen[choice] = true
		}
	}
	return d, nil
}

// FieldDefault resolves an inherited choice from the current configuration.
func (d Definition) FieldDefault(group, key string, values map[string]any) string {
	for _, field := range d.SettingsControls[group] {
		if field.ID != key {
			continue
		}
		for _, rule := range field.DefaultWhen {
			if rule.OtherThan != nil {
				for name := range values {
					if !slices.Contains(rule.OtherThan, name) {
						return rule.Value
					}
				}
				continue
			}
			if got, ok := values[rule.Field]; ok && fmt.Sprint(got) == rule.Equals {
				return rule.Value
			}
		}
		if field.Default != "" {
			return field.Default
		}
	}
	return "default"
}

func (d Definition) FieldVisible(group, key string, values map[string]any) bool {
	for _, field := range d.SettingsControls[group] {
		if field.ID != key {
			continue
		}
		for _, key := range field.Absent {
			if _, ok := values[key]; ok {
				return false
			}
		}
		for key, want := range field.When {
			got, _ := values[key].(string)
			if got == "" {
				got = d.FieldDefault(group, key, values)
			}
			if got != want {
				return false
			}
		}
	}
	return true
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
