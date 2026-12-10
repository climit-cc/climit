// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"reflect"
	"testing"
)

func TestPluginPanelImplementations(t *testing.T) {
	registry := []PluginInfo{
		{API: "parser", Name: "native", Version: "2", Default: true},
		{API: "parser", Name: "alt"},
	}
	config := map[string]any{"parser": "alt", "alpha": false, "import": "file"}
	got := (Definition{}).PluginPanel(config, registry)
	want := []PluginControl{
		{Label: "[-] alpha", API: "alpha", Field: "state"},
		{Label: "[+] parser", API: "parser", Field: "state"},
		{Label: "  Implementation: alt ▾", API: "parser", Field: "implementation",
			Choices: []string{"default (native@2)", "native@2", "alt"}, Selected: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
