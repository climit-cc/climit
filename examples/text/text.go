// Package text is an example CLI that can be run in the terminal or browser.
package text

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tui "github.com/climit-cc/climit"
	"github.com/climit-cc/climit/profile"
	"gopkg.in/yaml.v3"
)

//go:embed climit.yaml
var Definition []byte

func mapping(data []byte) (map[string]any, error) {
	var m map[string]any
	err := yaml.Unmarshal(data, &m)
	if plugins, ok := m["plugins"].(map[string]any); ok {
		return plugins, err
	}
	return m, err
}

func Profile() (*profile.Profile, error) {
	return profile.New(Definition, profile.Services{
		Runner: func(_ context.Context, _ int, input string, args []string) (string, error) {
			return Process(input, args)
		},
		Registry: func() []tui.SettingsChoice {
			return []tui.SettingsChoice{{API: "decorate", Name: "builtin", Default: true}}
		},
		ValidateSettings: func(m map[string]any) error {
			for k := range m {
				if k != "decorate" {
					return fmt.Errorf("unknown plugin %q", k)
				}
			}
			return nil
		},
		ReadSettingsFile: mapping, ParseSettings: func(s string) (map[string]any, error) { return mapping([]byte(s)) },
	})
}

func Process(input string, args []string) (string, error) {
	fs := flag.NewFlagSet("text", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("plain", false, "preserve case")
	upper := fs.Bool("upper", false, "uppercase")
	fs.BoolVar(upper, "uppercase", false, "uppercase")
	reverse := fs.Bool("reverse", false, "reverse each line")
	split := fs.Bool("split", false, "put each word on its own line")
	rainbow := fs.Bool("rainbow", false, "cycle rainbow colors over letters")
	prefix := fs.String("prefix", "", "prefix")
	trim := fs.Bool("trim", false, "trim whitespace")
	words := fs.Bool("words", false, "count words")
	lines := fs.Bool("lines", false, "count lines")
	plugin := fs.String("plugin", "", "plugin settings")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if *words && *lines {
		return "", errors.New("choose words or lines")
	}
	if *words {
		input = strconv.Itoa(len(strings.Fields(input)))
	} else if *lines {
		input = strconv.Itoa(len(strings.Split(strings.TrimSuffix(input, "\n"), "\n")))
	}
	if *trim {
		input = strings.TrimSpace(input)
	}
	if *upper {
		input = strings.ToUpper(input)
	}
	if *reverse {
		rows := strings.Split(input, "\n")
		for i, row := range rows {
			body, cr := strings.CutSuffix(row, "\r")
			letters := []rune(body)
			slices.Reverse(letters)
			rows[i] = string(letters)
			if cr {
				rows[i] += "\r"
			}
		}
		input = strings.Join(rows, "\n")
	}
	if *split {
		input = strings.Join(strings.Fields(input), "\n")
	}
	if *plugin != "" {
		m, err := mapping([]byte(*plugin))
		if err != nil {
			return "", err
		}
		if v, ok := m["decorate"]; ok && v != false {
			if opts, ok := v.(map[string]any); ok && opts["style"] == "quotes" {
				input = fmt.Sprintf("%q", input)
				if opts["suffix"] == true {
					input += "."
				}
			} else {
				input = "[" + input + "]"
			}
		}
	}
	if *rainbow {
		input = rainbowLetters(input)
	}
	return *prefix + input, nil
}

func rainbowLetters(input string) string {
	// ANSI 256-color red, orange, yellow, green, blue, indigo, violet.
	colors := [...]string{"196", "208", "226", "46", "33", "63", "165"}
	var out strings.Builder
	color := 0
	for _, r := range input {
		if !unicode.IsLetter(r) {
			out.WriteRune(r)
			continue
		}
		out.WriteString("\x1b[38;5;" + colors[color] + "m")
		out.WriteRune(r)
		out.WriteString("\x1b[39m")
		color = (color + 1) % len(colors)
	}
	return out.String()
}
