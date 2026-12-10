//go:build !darwin && !freebsd && !linux && !netbsd && !openbsd && !solaris && !dragonfly

// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "github.com/atotto/clipboard"

func WriteClipboard(text string) error {
	return clipboard.WriteAll(text)
}
