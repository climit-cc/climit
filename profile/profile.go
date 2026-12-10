// Package profile builds a session-enabled CLI application from a definition.
package profile

import (
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	tui "github.com/climit-cc/climit"
	"github.com/climit-cc/climit/textarea"
	"gopkg.in/yaml.v3"
)

type Output struct {
	Format   string          `yaml:"format"`
	Fields   tui.FieldValues `yaml:",inline"`
	Settings any             `yaml:"-"`
	Text     *string         `yaml:"output,omitempty"`
}

type Document struct {
	tui.SessionDocument[Output] `yaml:",inline"`
	Metadata                    map[string]any `yaml:",inline"`
}

// Services are operations provided by the CLI whose flags the definition describes.
type Services struct {
	Defaults         func(fields tui.FieldValues, config string) (tui.FieldValues, error)
	Validate         func(tui.FieldValues) error
	ParseSettings    func(string) (map[string]any, error)
	Registry         func() []tui.SettingsChoice
	ResolveSettings  func(map[string]any, string) (map[string]any, error)
	ValidateSettings func(map[string]any) error
	ReadSettingsFile func([]byte) (map[string]any, error)
	Runner           tui.Runner
}

type Profile struct {
	tui.Definition
	Services
}

type Options struct {
	Input                                                        tui.StartInput
	DefaultConfig, Session, Version, RepositoryURL, ShareBaseURL string
	Browser                                                      *tui.BrowserHost
	DefaultInput, UseHomeTemplate                                bool
	OutputFormats                                                []string
}

type Application struct {
	*tui.SessionApplication[Document, Output]
	profile *Profile
	state   Document
	options Options
}

func New(data []byte, services Services) (*Profile, error) {
	d, err := tui.DecodeDefinition(data)
	if err != nil {
		return nil, err
	}
	d.Help = strings.ReplaceAll(d.Help, "{last-pane-key}", strconv.Itoa(min(9, d.MaxOutputs)))
	p := &Profile{d, services}
	for _, f := range p.fields() {
		if len(f.Args) == 2 && strings.Contains(f.Args[1], "{value}") {
			p.addValueFlag(f.Args[0])
		}
	}
	p.addValueFlag(p.Command.SettingsFlag)
	if services.ReadSettingsFile == nil {
		p.ReadSettingsFile = func(b []byte) (map[string]any, error) {
			m, err := readFields(b)
			key := p.SettingsSection
			if _, ok := m[key]; !ok {
				key = p.Command.SettingsArgumentKey
			}
			if v, ok := m[key]; ok && key != "" {
				section, ok := v.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("%s must be a mapping", key)
				}
				return section, err
			}
			return m, err
		}
	}
	if services.ValidateSettings == nil {
		p.ValidateSettings = func(map[string]any) error { return nil }
	}
	if services.Registry == nil {
		p.Registry = func() []tui.SettingsChoice { return slices.Clone(p.SettingsChoices) }
	}
	return p, nil
}

func (p *Profile) addValueFlag(flag string) {
	name := strings.TrimLeft(flag, "-")
	if name != "" && !slices.Contains(p.Command.ValueFlags, name) {
		p.Command.ValueFlags = append(p.Command.ValueFlags, name)
	}
}

func (p *Profile) fresh() Document {
	s := Document{SessionDocument: tui.SessionDocument[Output]{WorkspaceSettings: p.Definition.Defaults(), Input: p.Input, Outputs: map[int]Output{}}, Metadata: map[string]any{p.Title: "unknown"}}
	for i, id := range p.Outputs {
		s.Outputs[i+1] = Output{Format: id, Fields: tui.FieldValues{}}
	}
	return s
}

func cloneOutput(o Output) Output {
	o.Fields = maps.Clone(o.Fields)
	if m, ok := o.Settings.(map[string]any); ok {
		o.Settings = cloneMap(m)
	}
	return o
}

func cloneMap(m map[string]any) map[string]any {
	n := maps.Clone(m)
	for k, v := range n {
		n[k] = cloneValue(v)
	}
	return n
}

func cloneValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		return cloneMap(value)
	case []any:
		result := make([]any, len(value))
		for i, item := range value {
			result[i] = cloneValue(item)
		}
		return result
	}
	return v
}

func (p *Profile) Open(input *textarea.Model, opt Options) (*Application, error) {
	a := &Application{profile: p, state: p.fresh(), options: opt}
	a.SessionApplication = tui.NewSessionApplication(&p.Definition, input, &a.state, tui.SessionAdapter[Document, Output]{
		Document:      func(s *Document) *tui.SessionDocument[Output] { return &s.SessionDocument },
		Decode:        p.decode,
		Encode:        p.encode,
		Text:          func(o *Output) **string { return &o.Text },
		Format:        func(o *Output) *string { return &o.Format },
		Fields:        func(o *Output) *tui.FieldValues { return &o.Fields },
		DefaultOutput: func() Output { return Output{Format: p.Formats[0].ID, Fields: tui.FieldValues{}} },
		CloneSettings: cloneOutput,
		EqualSettings: func(a, b Output) bool { a.Text, b.Text = nil, nil; return reflect.DeepEqual(a, b) },
	})
	a.SetRunner(p.Runner)
	a.SetHost(opt.Browser)
	if opt.ShareBaseURL != "" {
		a.ShareBaseURL = opt.ShareBaseURL
	}
	if opt.RepositoryURL != "" {
		a.RepositoryURL = opt.RepositoryURL
	}
	codec := p.codec()
	a.Bindings.ShareSession = codec.ShareSession
	a.Bindings.UnshareSession = codec.UnshareSession
	a.Bindings.PaneArgs = a.arguments
	a.Bindings.PaneRequest = a.paneRequest
	if p.SettingsSection != "" {
		a.bindSettings()
	}
	a.BindSessionPanel(tui.PanelExtensions{
		ConfiguredFields: true,
		Values:           a.values,
		Activate:         a.activate,
		Inherited:        a.inherited,
		Copy:             a.copySettings,
		Reset: func() tui.Command {
			a.StopPanes()
			meta := a.state.Metadata
			a.state = p.fresh()
			a.state.Metadata = meta
			a.Input.SetValue(p.Input)
			a.SyncSession()
			return a.RunAllWithNotice("Session reset")
		},
	})
	err := a.RestoreSession(opt.Session, opt.UseHomeTemplate, opt.DefaultInput, opt.OutputFormats)
	if opt.Version != "" {
		a.state.Metadata[p.Title] = opt.Version
	}
	return a, err
}

func (p *Profile) Start(args []string, opt Options) error {
	if opt.Session == "" {
		if err := tui.IgnoreSessionFiles(p.GitExclude); err != nil {
			return err
		}
		if err := p.MigrateSession(func(data, input []byte) ([]byte, error) {
			s, err := p.decode(data)
			if err != nil {
				return nil, err
			}
			s.Input = string(input)
			return p.encode(s)
		}); err != nil {
			return err
		}
	}
	return tui.StartSessionWithInput(&p.Definition, args, opt.OutputFormats, opt.DefaultInput, opt.Input, func(in *textarea.Model) (*tui.SessionApplication[Document, Output], error) {
		a, err := p.Open(in, opt)
		return a.SessionApplication, err
	}, p.parse)
}
func (a *Application) output() Output { return a.state.Outputs[a.Active+1] }
func display(f tui.PanelItem, v any) string {
	if v == nil {
		return ""
	}
	raw := fmt.Sprint(v)
	for label, value := range f.Values {
		if value == raw {
			return label
		}
	}
	return raw
}

func (a *Application) inherited(f tui.PanelItem) string {
	if a.profile.Services.Defaults == nil {
		return ""
	}
	vals, err := a.profile.Services.Defaults(a.output().Fields, a.options.DefaultConfig)
	if err != nil {
		return ""
	}
	return display(f, vals[f.Field])
}

func (a *Application) label(f tui.PanelItem) string {
	o := a.output()
	if len(f.Flags) > 0 {
		// Legacy documents can have several flags set. Priority specifies display order.
		for _, rule := range f.Prefer {
			ok := true
			for _, key := range rule.When {
				name, negated := strings.CutPrefix(key, "!")
				enabled, _ := o.Fields[name].(bool)
				if enabled == negated {
					ok = false
					break
				}
			}
			if ok {
				return rule.Value
			}
		}
		for _, label := range f.Choices {
			if o.Fields[f.Flags[label]] == true {
				return label
			}
		}
		return f.Choices[0]
	}
	v := display(f, o.Fields[f.Field])
	if v == "" && f.Kind == "preset" {
		return f.Choices[0]
	}
	return v
}

func (a *Application) values(bool) map[string][]tui.PanelValue {
	v := map[string][]tui.PanelValue{}
	for _, f := range a.profile.Panels["output"] {
		if f.Configured() && (len(f.Formats) == 0 || slices.Contains(f.Formats, a.output().Format)) {
			v[f.Field] = []tui.PanelValue{{Value: a.label(f)}}
		}
	}
	return v
}

func (a *Application) activate(sel tui.PanelSelection) tui.Command {
	f := sel.Item
	o := a.output()
	apply := func(value string) tui.Command {
		o.Fields = maps.Clone(o.Fields)
		if o.Fields == nil {
			o.Fields = tui.FieldValues{}
		}
		switch {
		case len(f.Flags) > 0:
			for _, key := range f.Flags {
				delete(o.Fields, key)
			}
			if key := f.Flags[value]; key != "" {
				o.Fields[key] = true
			}
		case f.Kind == "text":
			o.Fields = o.Fields.With(f.Field, strings.TrimSpace(value))
		case value == f.Choices[0]:
			delete(o.Fields, f.Field)
		case f.Kind == "integer":
			raw := value
			if v, ok := f.Values[value]; ok {
				raw = v
			}
			n, err := strconv.Atoi(raw)
			if err != nil {
				a.Status = err.Error()
				return nil
			}
			o.Fields[f.Field] = n
		default:
			o.Fields[f.Field] = value
		}
		if f.Kind == "preset" && value != f.Choices[0] && a.profile.Services.Defaults != nil {
			defaults, err := a.profile.Services.Defaults(tui.FieldValues{f.Field: value}, "")
			if err != nil {
				a.Status = err.Error()
				return nil
			}
			for _, k := range f.Resets {
				delete(o.Fields, k)
			}
			for _, k := range f.Applies {
				o.Fields[k] = defaults[k]
			}
		}
		if err := a.profile.validate(o); err != nil {
			a.Status = err.Error()
			return nil
		}
		return a.SaveOutput(o)
	}
	current := a.label(f)
	if f.Kind == "text" {
		if strings.ContainsAny(current, "\r\n") {
			return a.EditSettings()
		}
		return a.EditField(f.Label, "Enter: apply  Esc: cancel", current, apply)
	}
	if len(f.Choices) == 0 {
		return nil
	}
	choices := slices.Clone(f.Choices)
	inherited := a.inherited(f)
	if f.Custom {
		for _, v := range []string{inherited, current} {
			if v != "" && !slices.Contains(choices, v) {
				choices = append(choices, v)
			}
		}
	}
	labels := slices.Clone(choices)
	if inherited != "" && choices[0] == "default" {
		labels[0] = tui.DefaultChoice(inherited)
	}
	return a.OpenChoices(f.Field, labels, max(0, slices.Index(choices, current)), func(i int) tui.Command { return apply(choices[i]) })
}

func dump(value any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
