// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/climit-cc/climit/internal/ys"
)

// PluginField returns the editing and storage rules for one plugin option.
func (d Definition) PluginField(group, key string) Field {
	for _, field := range d.PluginControls[group] {
		if field.ID == key {
			return field
		}
	}
	return Field{ID: key}
}

// Text produces the editable representation, including explicit null values.
func (f Field) Text(values map[string]any) string {
	if f.Kind == "mapping-choice" {
		for _, choice := range f.Choices[1:] {
			if _, ok := values[choice]; ok {
				return choice
			}
		}
		return ""
	}
	if group, ok := values[f.Parent].(map[string]any); ok && f.Parent != "" {
		values = group
	}
	v, present := values[f.ID]
	if !present {
		return ""
	}
	if v == nil {
		return f.NullLabel
	}
	return fmt.Sprint(v)
}

var editPluginField = ys.Function("climit.settings", "field-edit")

// Set updates an option in its native form for storage and validation.
func (f Field) Set(values map[string]any, text string) error {
	var integer any
	var invalidChoice string
	if f.Kind == "integer" {
		if n, err := strconv.Atoi(text); err == nil {
			integer = n
		}
	} else if f.Kind == "mapping-choice" {
		invalidChoice = fmt.Sprintf("invalid %s choice %q", f.ID, text)
	}
	edit := editPluginField(f.Kind, ys.Strings(f.Choices), f.NullLabel, text, integer, invalidChoice)
	action := ys.Item(edit, 0).(string)
	value := ys.Item(edit, 1)
	switch action {
	case "error":
		return errors.New(value.(string))
	case "choice":
		for _, choice := range f.Choices[1:] {
			delete(values, choice)
		}
		if text != "default" {
			values[text] = map[string]any{}
		}
		return nil
	}
	if f.Parent != "" {
		child, _ := values[f.Parent].(map[string]any)
		if child == nil {
			child = map[string]any{}
			values[f.Parent] = child
		}
		values = child
	}
	if action == "remove" {
		delete(values, f.ID)
	} else {
		values[f.ID] = value
	}
	return nil
}
