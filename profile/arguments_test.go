package profile

import (
	"testing"

	tui "github.com/climit-cc/climit"
)

func TestReadConfiguredOption(t *testing.T) {
	p := &Profile{}
	p.Options = []string{"pretty", "wide"}
	p.OptionAliases = map[string][]string{"both": {"pretty", "wide"}, "empty": {}}
	p.Command.OptionsFlag = "-o"
	p.Command.Fields = []tui.PanelItem{
		{Field: "mode", Kind: "preset", Args: []string{"-o", "{value}"},
			Choices: []string{"default", "compact"}, Resets: []string{"width"}},
		{Field: "width", Kind: "integer", Args: []string{"-o", "width={value}"},
			Aliases: []string{"w"}},
		{Field: "label", Kind: "text", Args: []string{"-o", "label={value}!"}},
	}
	o := Output{Fields: tui.FieldValues{}}
	for _, item := range []string{"w=80", "label=café!", "no-both", "no-wide=1"} {
		if err := p.readOption(&o, item); err != nil {
			t.Fatalf("%s: %v", item, err)
		}
	}
	if o.Fields["width"] != 80 || o.Fields["label"] != "café" ||
		o.Fields["pretty"] != false || o.Fields["wide"] != true {
		t.Fatal(o.Fields)
	}
	if err := p.readOption(&o, "compact"); err != nil ||
		o.Fields["mode"] != "compact" || o.Fields["width"] != nil {
		t.Fatal(err, o.Fields)
	}
	for _, item := range []string{"unknown", "empty=maybe", "width=NaN"} {
		if err := p.readOption(&o, item); err == nil {
			t.Fatalf("accepted %q", item)
		}
	}
}
