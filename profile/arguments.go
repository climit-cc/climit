package profile

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	tui "github.com/climit-cc/climit"
)

func (p *Profile) fields() []tui.PanelItem {
	return slices.Concat(p.Panels["output"], p.Command.Fields)
}

func (p *Profile) validate(o Output) error {
	known := map[string]bool{}
	for _, k := range p.Options {
		known[k] = true
		if v := o.Fields[k]; v != nil {
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%s requires a boolean", k)
			}
		}
	}
	for _, f := range p.fields() {
		for _, k := range f.Flags {
			known[k] = true
			if v := o.Fields[k]; v != nil {
				if _, ok := v.(bool); !ok {
					return fmt.Errorf("%s requires a boolean", k)
				}
			}
		}
		if len(f.Args) == 0 {
			continue
		}
		known[f.Field] = true
		v := o.Fields[f.Field]
		if v == nil {
			continue
		}
		switch f.Kind {
		case "switch":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%s requires a boolean", f.Field)
			}
		case "integer":
			n, ok := v.(int)
			if !ok || !f.Custom && !slices.Contains(f.Choices, strconv.Itoa(n)) {
				return fmt.Errorf("invalid %s: %v", f.Field, v)
			}
		case "text":
			if _, ok := v.(string); !ok {
				return fmt.Errorf("%s requires text", f.Field)
			}
		default:
			if text, ok := v.(string); !ok || !slices.Contains(f.Choices, text) {
				return fmt.Errorf("invalid %s choice %v", f.Field, v)
			}
		}
	}
	for key := range o.Fields {
		if !known[key] {
			return fmt.Errorf("unknown option %q", key)
		}
	}
	if p.Validate != nil {
		return p.Validate(o.Fields)
	}
	return nil
}

func (a *Application) arguments(slot int) ([]string, error) {
	request, err := a.paneRequest(slot)
	return request.Args, err
}

func (a *Application) paneRequest(slot int) (tui.PaneRequest, error) {
	p := a.profile
	o := a.state.Outputs[slot+1]
	request := tui.PaneRequest{Format: o.Format, Fields: maps.Clone(o.Fields)}
	if err := p.validate(o); err != nil {
		return request, err
	}
	var args []string
	addOptions := func(parts []string) {
		if p.Command.OptionsFlag != "" && len(parts) == 2 && parts[0] == p.Command.OptionsFlag {
			request.Options = append(request.Options, parts[1])
		}
		args = append(args, parts...)
	}
	for _, f := range p.Formats {
		if f.ID == o.Format {
			if f.Flag != "" {
				args = append(args, f.Flag)
			}
			args = append(args, f.Args...)
			break
		}
	}
	for _, f := range p.fields() {
		if len(f.Formats) > 0 && !slices.Contains(f.Formats, o.Format) {
			continue
		}
		for _, label := range f.Choices {
			if k := f.Flags[label]; k != "" && o.Fields[k] == true {
				args = append(args, "--"+k)
			}
		}
		v := o.Fields[f.Field]
		if v == nil || v == "" || v == false || len(f.Choices) > 0 && v == f.Choices[0] {
			continue
		}
		parts := make([]string, 0, len(f.Args))
		for _, arg := range f.Args {
			parts = append(parts, strings.ReplaceAll(arg, "{value}", fmt.Sprint(v)))
		}
		addOptions(parts)
	}
	for _, key := range p.Options {
		if v, ok := o.Fields[key].(bool); ok {
			addOptions(p.ToggleArguments(key, v))
		}
	}
	if o.Settings != nil {
		m, err := a.resolve(slot)
		if err != nil {
			return request, err
		}
		request.Sections = map[string]map[string]any{p.SettingsSection: cloneMap(m)}
		if p.Command.SettingsFlag != "" {
			if key := p.Command.SettingsArgumentKey; key != "" {
				m = map[string]any{key: m}
			}
			data, err := dump(m)
			if err != nil {
				return request, err
			}
			args = append(args, p.Command.SettingsFlag, string(data))
		}
	}
	request.Args = args
	return request, nil
}

func (p *Profile) parse(args []string) (Output, error) {
	o := Output{Format: p.Formats[0].ID, Fields: tui.FieldValues{}}
	set := flag.NewFlagSet(p.Title, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	formats := make(map[string]*bool)
	for _, format := range p.Formats {
		selected := new(bool)
		formats[format.ID] = selected
		for _, arg := range append(slices.Clone(format.Aliases), format.Flag) {
			if arg != "" {
				set.BoolVar(selected, strings.TrimLeft(arg, "-"), false, "")
			}
		}
	}
	if name := p.Command.OptionsFlag; name != "" {
		set.Func(strings.TrimLeft(name, "-"), "", func(value string) error {
			for option := range strings.SplitSeq(value, ",") {
				if err := p.readOption(&o, strings.TrimSpace(option)); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if name := p.Command.SettingsFlag; name != "" {
		set.Func(strings.TrimLeft(name, "-"), "", func(value string) error {
			var settings map[string]any
			var err error
			if p.ParseSettings != nil {
				settings, err = p.ParseSettings(value)
			} else {
				settings, err = p.ReadSettingsFile([]byte(value))
			}
			if err != nil {
				return err
			}
			m, _ := o.Settings.(map[string]any)
			if m == nil {
				m = map[string]any{}
			}
			maps.Copy(m, settings)
			o.Settings = m
			return nil
		})
	}
	boolean := func(arg, key string) {
		set.BoolFunc(strings.TrimLeft(arg, "-"), "", func(value string) error {
			b, err := strconv.ParseBool(value)
			if err == nil {
				o.Fields[key] = b
			}
			return err
		})
	}
	for _, f := range p.fields() {
		for _, key := range f.Flags {
			boolean(key, key)
		}
		if len(f.Args) == 0 || f.Args[0] == p.Command.OptionsFlag {
			continue
		}
		name := strings.TrimLeft(f.Args[0], "-")
		if f.Kind == "switch" {
			boolean(name, f.Field)
			continue
		}
		set.Func(name, "", func(value string) error {
			if f.Kind == "integer" {
				n, err := strconv.Atoi(value)
				if err != nil {
					return err
				}
				o.Fields[f.Field] = n
			} else {
				o.Fields[f.Field] = value
			}
			return nil
		})
	}
	for _, key := range p.Options {
		if strings.HasPrefix(key, "-") {
			boolean(key, key)
		}
	}
	for alias, canonical := range p.Command.FlagAliases {
		if f := set.Lookup(strings.TrimLeft(canonical, "-")); f != nil {
			set.Var(f.Value, strings.TrimLeft(alias, "-"), "")
		}
	}
	flags, file, err := p.SplitInputArgs(args)
	if err != nil {
		return o, err
	}
	if file != "" && file != "-" {
		return o, fmt.Errorf("input file %q is not allowed", file)
	}
	if err = set.Parse(flags); err != nil {
		return o, err
	}
	seen := false
	for id, enabled := range formats {
		if *enabled {
			if seen {
				return o, errors.New("cannot migrate multiple formats")
			}
			seen = true
			o.Format = id
		}
	}
	return o, p.validate(o)
}

func (p *Profile) readOption(o *Output, item string) error {
	key, value, has := strings.Cut(item, "=")
	for _, f := range p.fields() {
		if len(f.Args) != 2 || f.Args[0] != p.Command.OptionsFlag {
			continue
		}
		if f.Kind == "preset" && !has && slices.Contains(f.Choices[1:], key) {
			o.Fields[f.Field] = key
			for _, k := range slices.Concat(f.Resets, f.Applies) {
				delete(o.Fields, k)
			}
			return nil
		}
		prefix, suffix, ok := strings.Cut(f.Args[1], "{value}")
		if !ok || prefix == "" {
			continue
		}
		raw := item
		if slices.Contains(f.Aliases, key) {
			raw = f.Field + "=" + value
		}
		if !strings.HasPrefix(raw, prefix) || !strings.HasSuffix(raw, suffix) {
			continue
		}
		v := strings.TrimSuffix(strings.TrimPrefix(raw, prefix), suffix)
		if f.Kind == "integer" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return err
			}
			o.Fields[f.Field] = n
		} else {
			o.Fields[f.Field] = v
		}
		return nil
	}
	key, neg := strings.CutPrefix(key, "no-")
	v := !neg
	if has {
		var err error
		v, err = strconv.ParseBool(value)
		if err != nil {
			return err
		}
	}
	names := p.OptionAliases[key]
	if names == nil {
		names = []string{key}
	}
	for _, k := range names {
		if !slices.Contains(p.Options, k) {
			return fmt.Errorf("unknown option %q", item)
		}
		o.Fields[k] = v
	}
	return nil
}

// OutputFormatFlags maps CLI flag names, including aliases, to output IDs.
