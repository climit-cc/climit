// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchSessionBrowser(t *testing.T) {
	for _, platform := range []string{"linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			dir := t.TempDir()
			name := "xdg-open"
			if platform == "darwin" {
				name = "open"
			}
			capture := filepath.Join(dir, "url")
			t.Setenv("CAPTURE", capture)
			t.Setenv("PATH", dir)
			path := filepath.Join(dir, name)
			script := "#!/bin/sh\nprintf '%s' \"$1\" > \"$CAPTURE\"\n"
			if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			link := "https://example.org/#session=test&literal=$(nothing)"
			if err := launchSessionBrowser(platform, link); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(capture)
			if err != nil || string(got) != link {
				t.Fatalf("URL changed: %q, %v", got, err)
			}
			if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			if launchSessionBrowser(platform, link) == nil {
				t.Fatal("opener failure was ignored")
			}
		})
	}
}
