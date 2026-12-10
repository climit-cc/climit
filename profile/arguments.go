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
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

func (p *Profile) fields() []tui.PanelItem {
	return slices.Concat(p.Panels["output"], p.Command.Fields)
}

var validateFields = ys.Function("climit.commands", "validate-fields")
var fieldArguments = ys.Function("climit.commands", "field-arguments")

func (p *Profile) fieldRules() *lang.Vector {
	var rules []any
	for _, f := range p.fields() {
		var flags []any
		for label, key := range f.Flags {
			flags = append(flags, label, key)
		}
		rules = append(rules, lang.NewVector(f.Field, f.Kind, ys.Strings(f.Choices),
			f.Custom, lang.NewMap(flags...), ys.Strings(f.Args), ys.Strings(f.Formats),
			ys.Strings(f.Aliases), ys.Strings(slices.Concat(f.Resets, f.Applies))))
	}
	return lang.NewVector(rules...)
}

func fieldValues(fields tui.FieldValues) lang.IPersistentMap {
	var pairs []any
	for key, v := range fields {
		var value any
		if v != nil {
			value = lang.NewVector(fmt.Sprintf("%T", v), fmt.Sprint(v))
		}
		pairs = append(pairs, key, value)
	}
	return lang.NewMap(pairs...)
}

func (p *Profile) validate(o Output) error {
	quoted := lang.NewFnFunc1(func(key any) any { return strconv.Quote(key.(string)) })
	if msg := validateFields(ys.Strings(p.Options), p.fieldRules(), fieldValues(o.Fields), quoted); msg != nil {
		return errors.New(msg.(string))
	}
	if p.Validate != nil {
		return p.Validate(o.Fields)
	}
	return nil
}

func (a *Application) arguments(slot int) ([]string, error) {
	p := a.profile
	o := a.state.Outputs[slot+1]
	if err := p.validate(o); err != nil {
		return nil, err
	}
	var args []string
	for _, f := range p.Formats {
		if f.ID == o.Format {
			if f.Flag != "" {
				args = append(args, f.Flag)
			}
			args = append(args, f.Args...)
			break
		}
	}
	args = append(args, ys.StringList(fieldArguments(p.fieldRules(), fieldValues(o.Fields), o.Format))...)
	for _, key := range p.Options {
		if v, ok := o.Fields[key].(bool); ok {
			args = append(args, p.ToggleArguments(key, v)...)
		}
	}
	if o.Plugin != nil {
		m, err := a.resolve(slot)
		if err != nil {
			return nil, err
		}
		if key := p.Command.PluginsKey; key != "" {
			m = map[string]any{key: m}
		}
		data, err := dump(m)
		if err != nil {
			return nil, err
		}
		args = append(args, p.Command.PluginsFlag, string(data))
	}
	return args, nil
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
	if name := p.Command.PluginsFlag; name != "" {
		set.Func(strings.TrimLeft(name, "-"), "", func(value string) error {
			var settings map[string]any
			var err error
			if p.ParsePlugins != nil {
				settings, err = p.ParsePlugins(value)
			} else {
				settings, err = p.ReadPluginFile([]byte(value))
			}
			if err != nil {
				return err
			}
			m, _ := o.Plugin.(map[string]any)
			if m == nil {
				m = map[string]any{}
			}
			maps.Copy(m, settings)
			o.Plugin = m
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

var readOption = ys.Function("climit.commands", "read-option")

func (p *Profile) readOption(o *Output, item string) error {
	key, value, assigned := strings.Cut(item, "=")
	var aliases []any
	for name, keys := range p.OptionAliases {
		if keys != nil {
			aliases = append(aliases, name, ys.Strings(keys))
		}
	}
	write := lang.NewFnFunc3(func(name, kind, text any) any {
		var value any = text
		var err error
		switch kind {
		case "integer":
			value, err = strconv.Atoi(text.(string))
		case "bool":
			value, err = strconv.ParseBool(text.(string))
		}
		if err == nil && name != nil {
			o.Fields[name.(string)] = value
		}
		return err
	})
	result := readOption(item, key, value, assigned, p.Command.OptionsFlag, p.fieldRules(),
		ys.Strings(p.Options), lang.NewMap(aliases...), lang.NewVector(write,
			lang.NewFnFunc1(func(key any) any { delete(o.Fields, key.(string)); return nil })))
	if result == "unknown" {
		return fmt.Errorf("unknown option %q", item)
	}
	err, _ := result.(error)
	return err
}

// OutputFormatFlags maps CLI flag names, including aliases, to output IDs.
func (p *Profile) OutputFormatFlags() map[string]string {
	m := map[string]string{}
	for _, f := range p.Formats {
		m[strings.TrimLeft(f.Flag, "-")] = f.ID
		for _, a := range f.Aliases {
			m[strings.TrimLeft(a, "-")] = f.ID
		}
	}
	return m
}
