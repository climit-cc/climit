// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

// Command site-config reads the browser page settings from a workspace definition.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/climit-cc/climit"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: site-config DEFINITION")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	d, err := climit.DecodeDefinition(data)
	if err != nil {
		log.Fatal(err)
	}
	page := struct {
		climit.Site
		AppName     string   `json:"appName"`
		IgnoredKeys []string `json:"ignoredKeys"`
	}{d.Site, d.Title, d.IgnoredKeys}
	if err = json.NewEncoder(os.Stdout).Encode(page); err != nil {
		log.Fatal(err)
	}
}
