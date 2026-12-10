package main

import (
	"fmt"
	"io"
	"os"

	"github.com/climit-cc/climit/examples/text"
	"github.com/climit-cc/climit/profile"
)

func main() {
	args := os.Args[1:]
	var err error
	if len(args) == 0 || args[0] == "--tui" {
		p, e := text.Profile()
		err = e
		if err == nil {
			if len(args) > 0 {
				args = args[1:]
			}
			err = p.Start(args, profile.Options{})
		}
	} else {
		var data []byte
		data, err = io.ReadAll(os.Stdin)
		if err == nil {
			var out string
			out, err = text.Process(string(data), args)
			fmt.Print(out)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
