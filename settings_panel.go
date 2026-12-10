// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
)

type SettingsChoice struct {
	API, Name, Version string
	Default            bool
}

type SettingsControl struct {
	Label, API, Field string
	Choices           []string
	Selected          int
}

// SectionControls combines the linked implementations and configured fields.
func (d Definition) SectionControls(mapping map[string]any, registry []SettingsChoice) (controls []SettingsControl) {
	apis := map[string]bool{}
	for _, r := range registry {
		apis[r.API] = true
	}
	for api := range mapping {
		if api == d.SettingsImportKey {
			continue
		}
		apis[api] = true
	}
	names := []string{}
	for api := range apis {
		names = append(names, api)
	}
	sort.Strings(names)
	for _, api := range names {
		value, exists := mapping[api]
		marker := "[-]"
		if exists && !d.SettingDisabled(api, value) {
			marker = "[+]"
		}
		controls = append(controls, SettingsControl{
			Label: marker + " " + api, API: api, Field: "state",
		})
		disabled := d.SettingDisabled(api, value)
		if !exists || (disabled && !slices.Contains(d.EditDisabledSettings, api)) {
			continue
		}
		cfg := d.SettingMapping(api, value)
		choices := []string{"default"}
		for _, r := range registry {
			if r.API == api {
				name := r.Name
				if r.Version != "" {
					name += "@" + r.Version
				}
				choices = append(choices, name)
				if r.Default {
					choices[0] = DefaultChoice(name)
				}
			}
		}
		selected := "default"
		if name, ok := cfg["name"].(string); ok {
			selected = name
		}
		if v, ok := cfg["version"].(string); ok {
			selected += "@" + v
		}
		// The default choice is not a separate implementation.
		if len(choices) > 2 && !disabled {
			label := "  Implementation: ▾"
			if selected != "default" {
				label = "  Implementation: " + selected + " ▾"
			}
			controls = append(controls, SettingsControl{
				Label: label,
				API:   api, Field: "implementation", Choices: choices,
				Selected: max(0, slices.Index(choices, selected)),
			})
		}
		if selected != "default" && selected != api {
			continue
		}
		for _, spec := range d.SettingsControls[api] {
			field := SettingsControl{API: api, Field: spec.ID, Choices: spec.Choices}
			if !d.SettingVisible(api, field.Field, cfg) {
				continue
			}
			text := spec.Text(cfg)
			if spec.Kind == "document" {
				text = ""
				if cfg[spec.ID] != nil {
					text = "configured"
				}
			}
			if len(field.Choices) > 0 {
				defaultValue := d.FieldDefault(api, field.Field, cfg)
				field.Choices = InheritedChoices(field.Choices, defaultValue)
				field.Selected = max(0, slices.Index(field.Choices, text))
			}
			field.Label = "  " + field.Field + ":"
			if text != "" {
				field.Label += " " + text
			}
			if len(field.Choices) > 0 {
				field.Label += " ▾"
			} else {
				field.Label += " [Edit]"
			}
			controls = append(controls, field)
		}
	}
	return controls
}

func (d Definition) SettingDisabled(api string, value any) bool {
	if value == false {
		return true
	}
	config := d.SettingMapping(api, value)
	if disabled, ok := config[d.SettingsDisableKey].(bool); ok {
		return disabled
	}
	if shorthand, ok := config[d.SettingsDisableKey].(map[string]any); ok {
		return len(shorthand) == 0
	}
	return false
}

// SettingMapping expands shorthand values into an editable mapping.
func (d Definition) SettingMapping(api string, value any) map[string]any {
	switch v := value.(type) {
	case map[string]any:
		return v
	case bool:
		if !v && slices.Contains(d.EditDisabledSettings, api) {
			return map[string]any{d.SettingsDisableKey: true}
		}
	case string:
		if fields, ok := d.SettingsShorthands[api][v]; ok {
			return maps.Clone(fields)
		}
		name, version, _ := strings.Cut(v, "@")
		cfg := map[string]any{"name": name}
		if version != "" {
			cfg["version"] = version
		}
		return cfg
	}
	return map[string]any{}
}

func (d Definition) SettingVisible(api, field string, cfg map[string]any) bool {
	if name, _ := cfg["name"].(string); name != "" && name != api {
		return false
	}
	if slices.Contains(d.EditDisabledSettings, api) && field != d.SettingsDisableKey && d.SettingDisabled(api, cfg) {
		return false
	}
	return d.FieldVisible(api, field, cfg)
}

// SetSettingValue returns a copy so that the host can validate the edited
// entry before replacing the live configuration.
func (d Definition) SetSettingValue(mapping map[string]any, c SettingsControl, value string) (map[string]any, error) {
	next := maps.Clone(mapping)
	if next == nil {
		next = map[string]any{}
	}
	cfg := maps.Clone(d.SettingMapping(c.API, next[c.API]))
	if strings.HasPrefix(value, "default (") && strings.HasSuffix(value, ")") {
		value = "default"
	}
	switch c.Field {
	case "state":
		switch value {
		case "Default", "Disabled":
			delete(next, c.API)
		case "Enabled":
			next[c.API] = true
		}
	case "implementation":
		delete(cfg, "name")
		delete(cfg, "version")
		if value != "default" {
			name, version, _ := strings.Cut(value, "@")
			cfg["name"] = name
			if version != "" {
				cfg["version"] = version
			}
		}
		next[c.API] = cfg
	default:
		if !d.SettingVisible(c.API, c.Field, cfg) {
			return nil, errors.New("this option does not apply to the selected configuration")
		}
		f := d.SettingField(c.API, c.Field)
		if nested, ok := cfg[f.Parent].(map[string]any); f.Parent != "" && ok {
			cfg[f.Parent] = maps.Clone(nested)
		}
		if err := f.Set(cfg, value); err != nil {
			return nil, err
		}
		next[c.API] = cfg
	}
	return next, nil
}
