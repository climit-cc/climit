//go:build js && wasm

// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package browser

import (
	"encoding/json"
	"os"
	"syscall/js"

	"github.com/climit-cc/climit"
	"gopkg.in/yaml.v3"
)

// Worker serves the application's processor inside an isolated browser worker.
func Worker(environment map[string]string, process func(string, []string) (string, error)) {
	serveWorker(environment, "processCLI", func(args []js.Value) (string, error) {
		var flags []string
		if err := json.Unmarshal([]byte(args[1].String()), &flags); err != nil {
			return "", err
		}
		return process(args[0].String(), flags)
	})
}

// PaneWorker serves structured pane requests inside an isolated browser worker.
func PaneWorker(environment map[string]string, process func(climit.PaneRequest) (string, error)) {
	serveWorker(environment, "processPane", func(args []js.Value) (string, error) {
		var request climit.PaneRequest
		if err := yaml.Unmarshal([]byte(args[0].String()), &request); err != nil {
			return "", err
		}
		return process(request)
	})
}

func serveWorker(environment map[string]string, name string, process func([]js.Value) (string, error)) {
	os.Clearenv()
	for name, value := range environment {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
	run := js.FuncOf(func(_ js.Value, args []js.Value) any {
		text, err := process(args)
		message := ""
		if err != nil {
			message = err.Error()
		}
		return map[string]any{"text": text, "error": message}
	})
	js.Global().Set(name, run)
	js.Global().Call("postMessage", map[string]any{"ready": true})
	select {}
}
