// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"gopkg.in/yaml.v3"
)

type definitionVersion [3]int

var (
	minDefinitionVersion = definitionVersion{0, 2, 0}
	maxDefinitionVersion = definitionVersion{0, 3, 0}
)

func (v definitionVersion) String() string {
	return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2])
}

func checkDefinitionVersion(node yaml.Node) error {
	var v definitionVersion
	_, err := fmt.Sscanf(node.Value, "v%d.%d.%d", &v[0], &v[1], &v[2])
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" || err != nil ||
		v.String() != node.Value || min(v[0], v[1], v[2]) < 0 {
		return errors.New("climit must be a release version such as v0.2.0")
	}
	if slices.Compare(v[:], minDefinitionVersion[:]) < 0 ||
		slices.Compare(v[:], maxDefinitionVersion[:]) >= 0 {
		return fmt.Errorf("unsupported climit definition version %s (requires >=%s and <%s)",
			v, minDefinitionVersion, maxDefinitionVersion)
	}
	return nil
}

// The grouped document is normalized into Definition so existing Go callers
// and unversioned YAML definitions keep using the same runtime fields.
type definitionDocument struct {
	Definition `yaml:",inline"`
	Version    string `yaml:"climit"`
	// Accept the former app-level setting so older definitions still load.
	LegacyInputIcons string `yaml:"input-icons"`
	Settings         struct {
		Section      string
		SectionAlias string `yaml:"section-alias"`
		ImportKey    string `yaml:"import-key"`
		DisableKey   string `yaml:"disable-key"`
		File         string
		Template     string
		Shorthands   map[string]map[string]map[string]any
		Controls     map[string][]Field
		Choices      []SettingsChoice
		EditDisabled []string `yaml:"edit-disabled"`
	}
	Session struct {
		File         string
		Template     string
		Legacy       struct{ Path, Settings, Input string }
		GitExclude   []string `yaml:"git-exclude"`
		Fields       []string
		Header       string
		Descriptions map[string]string
	}
}

func decodeDefinitionDocument(data []byte) (Definition, error) {
	var keys map[string]yaml.Node
	if err := yaml.Unmarshal(data, &keys); err != nil {
		return Definition{}, err
	}
	version, versioned := keys["climit"]
	if versioned {
		if err := checkDefinitionVersion(version); err != nil {
			return Definition{}, err
		}
		for _, key := range []string{
			"settings-section", "settings-section-alias", "settings-import-key",
			"settings-disable-key", "settings-file", "settings-template",
			"settings-shorthands", "settings-controls", "settings-choices",
			"edit-disabled-settings", "session-file", "session-template",
			"legacy-session", "git-exclude", "session-fields", "session-header",
			"descriptions",
		} {
			if _, exists := keys[key]; exists {
				return Definition{}, fmt.Errorf(
					"climit %s requires grouped settings and session fields: move %q",
					version.Value, key)
			}
		}
	} else {
		for _, key := range []string{"settings", "session"} {
			if _, exists := keys[key]; exists {
				return Definition{}, fmt.Errorf("%s requires a climit definition version", key)
			}
		}
	}

	var doc definitionDocument
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return Definition{}, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return Definition{}, errors.New("expected one TUI definition")
	}

	d := doc.Definition
	if versioned {
		d.SettingsSection = doc.Settings.Section
		d.SettingsSectionAlias = doc.Settings.SectionAlias
		d.SettingsImportKey = doc.Settings.ImportKey
		d.SettingsDisableKey = doc.Settings.DisableKey
		d.SettingsFile = doc.Settings.File
		d.SettingsTemplate = doc.Settings.Template
		d.SettingsShorthands = doc.Settings.Shorthands
		d.SettingsControls = doc.Settings.Controls
		d.SettingsChoices = doc.Settings.Choices
		d.EditDisabledSettings = doc.Settings.EditDisabled
		d.SessionFile = doc.Session.File
		d.SessionTemplate = doc.Session.Template
		d.LegacySession = doc.Session.Legacy
		d.GitExclude = doc.Session.GitExclude
		d.SessionFields = doc.Session.Fields
		d.SessionHeader = doc.Session.Header
		d.Descriptions = doc.Session.Descriptions
	}
	return d, nil
}
