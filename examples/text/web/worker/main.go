//go:build js && wasm

package main

import (
	"github.com/climit-cc/climit/browser"
	"github.com/climit-cc/climit/examples/text"
)

func main() { browser.Worker(nil, text.Process) }
