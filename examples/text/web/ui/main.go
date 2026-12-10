//go:build js && wasm

package main

import (
	"github.com/climit-cc/climit/browser"
	"github.com/climit-cc/climit/examples/text"
)

func main() {
	p, err := text.Profile()
	if err != nil {
		panic(err)
	}
	browser.RunProfile(p)
}
