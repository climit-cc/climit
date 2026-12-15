// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// SettingField returns the editing and storage rules for one section field.
func (d Definition) SettingField(group, key string) Field {
	for _, field := range d.SettingsControls[group] {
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

// Set updates an option in its native form for storage and validation.
func (f Field) Set(values map[string]any, text string) error {
	if f.Kind == "mapping-choice" {
		if text != "default" && !slices.Contains(f.Choices[1:], text) {
			return fmt.Errorf("invalid %s choice %q", f.ID, text)
		}
		for _, choice := range f.Choices[1:] {
			delete(values, choice)
		}
		if text != "default" {
			values[text] = map[string]any{}
		}
		return nil
	}
	value := any(text)
	switch {
	case text == "" || text == "default":
	case f.NullLabel != "" && text == f.NullLabel:
		value = nil
	case f.Kind == "integer":
		n, err := strconv.Atoi(text)
		if err != nil {
			if f.NullLabel == "" {
				return errors.New("enter an integer or default")
			}
			return fmt.Errorf("enter an integer, default, or %s", f.NullLabel)
		}
		value = n
	case f.Kind == "boolean":
		switch text {
		case "true":
			value = true
		case "false":
			value = false
		default:
			return errors.New("expected true or false")
		}
	}
	if f.Parent != "" {
		child, _ := values[f.Parent].(map[string]any)
		if child == nil {
			child = map[string]any{}
			values[f.Parent] = child
		}
		values = child
	}
	if text == "" || text == "default" {
		delete(values, f.ID)
	} else {
		values[f.ID] = value
	}
	return nil
}
