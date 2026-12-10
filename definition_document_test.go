package climit

import (
	"reflect"
	"strings"
	"testing"
)

const minimalDefinition = `title: test
layout: grid
split: {min: 0.2, default: 0.7, max: 0.8}
max-outputs: 1
outputs: [text]
formats:
- {id: text, label: Text}
`

func TestDefinitionVersions(t *testing.T) {
	for _, tc := range []struct {
		name, document, want string
	}{
		{"legacy", "", ""},
		{"first supported", "climit: v0.2.0\n", ""},
		{"later patch", "climit: v0.2.15\n", ""},
		{"older", "climit: v0.1.0\n", "unsupported climit definition version v0.1.0"},
		{"newer schema", "climit: v0.3.0\nfuture-key: true\n", "unsupported climit definition version v0.3.0"},
		{"malformed", "climit: v0.2\n", "climit must be a release version"},
		{"null", "climit: null\n", "climit must be a release version"},
		{"missing marker", "settings: {section: plugins}\n", "settings requires a climit definition version"},
		{"old field in new schema", "climit: v0.2.0\nsession-file: old.yaml\n", "move \"session-file\""},
		{"unknown nested field", "climit: v0.2.0\nsession: {filename: test.yaml}\n", "field filename not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeDefinition([]byte(tc.document + minimalDefinition))
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestGroupedDefinitionMatchesLegacy(t *testing.T) {
	const legacy = `settings-section: extras
settings-section-alias: extra
settings-import-key: import
settings-disable-key: disable
settings-file: extras.yaml
settings-template: '# extra settings'
settings-shorthands: {extra: {off: {disable: true}}}
settings-controls: {extra: [{id: mode, choices: [default, auto]}]}
settings-choices: [{api: extra, name: builtin, default: true}]
edit-disabled-settings: [extra]
session-file: .test.yaml
session-template: .test/session.yaml
legacy-session: {path: .test, settings: session.yaml, input: input.txt}
git-exclude: [.test.yaml]
session-fields: [mode]
session-header: '# test session'
descriptions: {mode: Testing mode}
`
	const grouped = `climit: v0.2.0
settings:
  section: extras
  section-alias: extra
  import-key: import
  disable-key: disable
  file: extras.yaml
  template: '# extra settings'
  shorthands: {extra: {off: {disable: true}}}
  controls: {extra: [{id: mode, choices: [default, auto]}]}
  choices: [{api: extra, name: builtin, default: true}]
  edit-disabled: [extra]
session:
  file: .test.yaml
  template: .test/session.yaml
  legacy: {path: .test, settings: session.yaml, input: input.txt}
  git-exclude: [.test.yaml]
  fields: [mode]
  header: '# test session'
  descriptions: {mode: Testing mode}
`
	want, err := DecodeDefinition([]byte(legacy + minimalDefinition))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDefinition([]byte(grouped + minimalDefinition))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grouped definition is %#v, want %#v", got, want)
	}
}
