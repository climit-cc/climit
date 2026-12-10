//go:build js && wasm

// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package browser

import (
	"encoding/json"
	"os"
	"syscall/js"
)

// Worker serves the application's processor inside an isolated browser worker.
func Worker(environment map[string]string, process func(string, []string) (string, error)) {
	os.Clearenv()
	for name, value := range environment {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
	run := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var flags []string
		text := ""
		err := json.Unmarshal([]byte(args[1].String()), &flags)
		if err == nil {
			text, err = process(args[0].String(), flags)
		}
		message := ""
		if err != nil {
			message = err.Error()
		}
		return map[string]any{"text": text, "error": message}
	})
	js.Global().Set("processCLI", run)
	js.Global().Call("postMessage", map[string]any{"ready": true})
	select {}
}
