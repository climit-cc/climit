// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"path/filepath"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestInputGlyphProbeRequiresCoverage(t *testing.T) {
	for _, replies := range [][]any{
		{
			uv.UnknownOscEvent("\x1b]7771;!;8630;215\x07"),
			uv.UnknownOscEvent("\x1b]7771;!;8630;8631;215\x07"),
		},
		{
			uv.UnknownApcEvent("\x1b_25a1;q;cp=21B6;status=system\x1b\\"),
			uv.UnknownApcEvent("\x1b_25a1;q;cp=21B7;status=glossary\x1b\\"),
			uv.UnknownApcEvent("\x1b_25a1;q;cp=D7;status=system\x1b\\"),
		},
	} {
		w := layoutWorkspace()
		probe := inputGlyphProbe{enable: w.useDetectedInputGlyphs}
		for i, reply := range replies {
			if !probe.handle(reply) {
				t.Fatalf("did not recognize %v", reply)
			}
			if got, want := w.inputControls().unicode, i == len(replies)-1; got != want {
				t.Fatalf("Unicode controls = %t, want %t after %v", got, want, reply)
			}
		}
		w.inputIcons = asciiInputIcons
		if w.inputControls().unicode || w.probeInputGlyphs() {
			t.Fatal("explicit ASCII setting was overridden")
		}
	}
}

func TestInputIconPreferenceAcrossWorkspaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "climit", "input-icons")
	w := layoutWorkspace()
	w.Definition.Panels = map[string][]PanelItem{"global": {{Heading: "Workspace"}}}
	w.useInputIconsFile(path)
	if !w.probeInputGlyphs() || w.inputControls().unicode {
		t.Fatal("a missing preference did not default to auto")
	}

	w.GlobalRow = w.GlobalPanel().FieldID("input-icons", 0)
	w.ActivateGlobal(nil, nil)
	if choices := w.StandardChoices(); len(choices) != 3 || choices[w.Choice] != "Auto" {
		t.Fatalf("unexpected input icon choices: %v", choices)
	}
	w.Choice = int(unicodeInputIcons)
	if cmd, ok := w.ChooseWorkspaceSetting(nil); !ok || cmd != nil || !w.inputControls().unicode {
		t.Fatal("selecting Unicode did not apply and save the preference")
	}

	other := layoutWorkspace()
	other.Definition.Title = "another CLI"
	other.useInputIconsFile(path)
	if !other.inputControls().unicode || other.probeInputGlyphs() {
		t.Fatal("another CLI did not load the Unicode preference")
	}
	probe := inputGlyphProbe{auto: other.probeInputGlyphs}
	if probe.query() != nil {
		t.Fatal("explicit Unicode unexpectedly queried the terminal")
	}
	other.setInputIcons(autoInputIcons)
	if probe.query() == nil || probe.query() != nil {
		t.Fatal("switching to Auto did not trigger exactly one glyph query")
	}
}
