package climit

import (
	"flag"
	"strings"
)

func (d Definition) OutputFormatFlags() map[string]string {
	m := map[string]string{}
	for _, f := range d.Formats {
		m[strings.TrimLeft(f.Flag, "-")] = f.ID
		for _, a := range f.Aliases {
			m[strings.TrimLeft(a, "-")] = f.ID
		}
	}
	return m
}

// Track each occurrence while retaining normal CLI boolean flag behavior.
type tuiOutputFlag struct {
	flag.Value
	format  string
	outputs *[]string
}

func (f tuiOutputFlag) String() string {
	if f.Value == nil {
		return "false"
	}
	return f.Value.String()
}

func (f tuiOutputFlag) IsBoolFlag() bool { return true }

func (f tuiOutputFlag) Set(value string) error {
	if err := f.Value.Set(value); err != nil {
		return err
	}
	if f.String() == "true" {
		*f.outputs = append(*f.outputs, f.format)
	}
	return nil
}

// TrackOutputFlags records enabled format flags in command-line order.
func (d Definition) TrackOutputFlags(flags *flag.FlagSet, outputs *[]string) {
	for name, format := range d.OutputFormatFlags() {
		if f := flags.Lookup(name); f != nil {
			f.Value = tuiOutputFlag{f.Value, format, outputs}
		}
	}
}
