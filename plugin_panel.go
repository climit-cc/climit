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

type PluginInfo struct {
	API, Name, Version string
	Default            bool
}

type PluginControl struct {
	Label, API, Field string
	Choices           []string
	Selected          int
}

// PluginPanel combines the linked implementations and configured fields.
func (d Definition) PluginPanel(mapping map[string]any, registry []PluginInfo) (controls []PluginControl) {
	apis := map[string]bool{}
	for _, r := range registry {
		apis[r.API] = true
	}
	for api := range mapping {
		if api == "import" {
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
		if exists && !d.PluginDisabled(api, value) {
			marker = "[+]"
		}
		controls = append(controls, PluginControl{
			Label: marker + " " + api, API: api, Field: "state",
		})
		disabled := d.PluginDisabled(api, value)
		if !exists || (disabled && !slices.Contains(d.EditDisabledPlugins, api)) {
			continue
		}
		cfg := d.PluginConfig(api, value)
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
			controls = append(controls, PluginControl{
				Label: label,
				API:   api, Field: "implementation", Choices: choices,
				Selected: max(0, slices.Index(choices, selected)),
			})
		}
		if selected != "default" && selected != api {
			continue
		}
		for _, spec := range d.PluginControls[api] {
			field := PluginControl{API: api, Field: spec.ID, Choices: spec.Choices}
			if !d.PluginFieldVisible(api, field.Field, cfg) {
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

func (d Definition) PluginDisabled(api string, value any) bool {
	if value == false {
		return true
	}
	config := d.PluginConfig(api, value)
	if disabled, ok := config["disable"].(bool); ok {
		return disabled
	}
	if shorthand, ok := config["disable"].(map[string]any); ok {
		return len(shorthand) == 0
	}
	return false
}

// PluginConfig expands shorthand values into an editable mapping.
func (d Definition) PluginConfig(api string, value any) map[string]any {
	switch v := value.(type) {
	case map[string]any:
		return v
	case bool:
		if !v && slices.Contains(d.EditDisabledPlugins, api) {
			return map[string]any{"disable": true}
		}
	case string:
		if fields, ok := d.PluginShorthands[api][v]; ok {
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

func (d Definition) PluginFieldVisible(api, field string, cfg map[string]any) bool {
	if name, _ := cfg["name"].(string); name != "" && name != api {
		return false
	}
	if slices.Contains(d.EditDisabledPlugins, api) && field != "disable" && d.PluginDisabled(api, cfg) {
		return false
	}
	return d.FieldVisible(api, field, cfg)
}

// SetPluginValue returns a copy so that the host can validate the edited
// plugin before replacing the live configuration.
func (d Definition) SetPluginValue(mapping map[string]any, c PluginControl, value string) (map[string]any, error) {
	next := maps.Clone(mapping)
	if next == nil {
		next = map[string]any{}
	}
	cfg := maps.Clone(d.PluginConfig(c.API, next[c.API]))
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
		if !d.PluginFieldVisible(c.API, c.Field, cfg) {
			return nil, errors.New("this option does not apply to the selected plugin configuration")
		}
		f := d.PluginField(c.API, c.Field)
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
