package climit

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/climit-cc/climit/event"
)

func layoutWorkspace() *Workspace {
	d := Definition{Title: "Counter", Layout: "grid", Layover: true, MaxOutputs: 6, Layouts: []string{"columns", "rows", "stacked", "grid"}, Split: SplitRange{Min: .2, Default: .7, Max: .8}, Outputs: []string{"count"}, Formats: []Format{{ID: "count", Label: "Count"}}, Shortcuts: map[string]string{"maximize": "ctrl+x", "insert": "ctrl+g"}}
	w := d.NewApplication(nil)
	w.Width, w.Height = 300, 60
	return w
}

func TestWorkspaceGeometry(t *testing.T) {
	w := layoutWorkspace()
	for _, layout := range w.Definition.Layouts {
		for count := 1; count <= 6; count++ {
			for _, size := range [][2]int{{240, 80}, {120, 40}, {60, 20}, {20, 8}} {
				for _, side := range []string{"", "global", "output", "help"} {
					w.Settings.Layout = layout
					w.Settings.Count = count
					w.Width, w.Height = size[0], size[1]
					w.Sidebar = side
					w.arrange()
					rects := []Rect{w.InputRect, w.SideRect}
					for i := 0; i < count; i++ {
						rects = append(rects, w.Panes[i].Rect)
					}
					for i, r := range rects {
						if r.W == 0 {
							continue
						}
						if r.X < 0 || r.Y < 1 || r.X+r.W > w.Width || r.Y+r.H > w.Height-1 {
							t.Fatalf("out of bounds %s %v: %+v", layout, size, r)
						}
						for j, q := range rects {
							if i != 1 && j != 1 && j < i && q.W > 0 && r.X < q.X+q.W && q.X < r.X+r.W && r.Y < q.Y+q.H && q.Y < r.Y+r.H {
								t.Fatal("overlapping panes")
							}
						}
					}
					view := strings.Split(w.Screen().Content, "\n")
					if len(view) != w.Height {
						t.Fatalf("view height %d, want %d", len(view), w.Height)
					}
					for _, line := range view {
						if DisplayWidth(line) > w.Width {
							t.Fatal("view overflow")
						}
					}
				}
			}
		}
	}
	if GridColumns(120, 30, 6) == GridColumns(60, 60, 6) {
		t.Fatal("grid should adapt to aspect ratio")
	}
}

func TestColumnsGridAndNarrowSidebar(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Count = 4
	w.Settings.Layout = "columns"
	w.arrange()
	for i := range 4 {
		r := w.Panes[i].Rect
		if r.Y != w.InputRect.Y || r.H != w.InputRect.H || r.W != w.InputRect.W {
			t.Fatal("columns are not equal full-height panes")
		}
	}
	w.Settings.Layout = "grid"
	w.Width = 180
	w.arrange()
	if w.Panes[2].Rect.Y <= w.Panes[0].Rect.Y {
		t.Fatal("grid did not form rows")
	}
	w.Settings.Layout = "grid"
	w.Width = 60
	w.SetFocus(Focus{Kind: "input"})
	for _, side := range []string{"global", "output", "help"} {
		w.OpenSide(side)
		w.arrange()
		if w.SideRect.W == 0 || w.InputRect.W == 0 || w.SideRect.X != (w.Width-w.SideRect.W)/2 {
			t.Fatal("sidebar replaced focused input")
		}
	}
	w.SetFocus(Focus{Kind: "output", Slot: 2})
	w.SetFocus(Focus{Kind: "side"})
	w.arrange()
	if w.SideRect.W == 0 || w.Panes[2].Rect.W == 0 {
		t.Fatal("sidebar replaced focused output")
	}
}

func TestColumnsRemainVisibleWithSidebar(t *testing.T) {
	w := layoutWorkspace()
	w.Width, w.Height = 174, 47
	w.Settings.Layout = "columns"
	for count := 1; count <= 6; count++ {
		w.Settings.Count = count
		for _, side := range []string{"global", "output", "help"} {
			w.Sidebar = side
			w.SetFocus(Focus{Kind: "side"})
			w.arrange()
			if w.Single || w.InputRect.W < 3 || w.SideRect.W == 0 {
				t.Fatalf("%d outputs with %s collapsed", count, side)
			}
			last := w.InputRect.X + w.InputRect.W
			for i := 0; i < count; i++ {
				r := w.Panes[i].Rect
				if r.W < 3 || r.X != last || r.Y != w.InputRect.Y || r.H != w.InputRect.H {
					t.Fatalf("missing column %d: %+v", i+1, r)
				}
				last = r.X + r.W
			}
			if last != w.Width {
				t.Fatal("columns do not fill available width")
			}
		}
	}
}

func TestGridInputMatchesOutputColumnWidth(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Layout = "grid"
	w.Height = 60
	for _, width := range []int{180, 181, 240} {
		w.Width = width
		for _, side := range []string{"", "global", "help"} {
			w.Sidebar = side
			for count := 1; count <= 6; count++ {
				w.Settings.Count = count
				w.arrange()
				if w.Single {
					t.Fatal("expected grid to fit")
				}
				for i := 0; i < count; i++ {
					delta := w.Panes[i].Rect.W - w.InputRect.W
					if delta < -1 || delta > 1 {
						t.Fatalf("width %d, %s, count %d: input %d, output %d", width, side, count, w.InputRect.W, w.Panes[i].Rect.W)
					}
				}
			}
		}
	}
}

func TestGridAdditionFillsEmptyCell(t *testing.T) {
	d := *layoutWorkspace().Definition
	d.MaxOutputs = 12
	d.Outputs = make([]string, 8)
	for i := range d.Outputs {
		d.Outputs[i] = "count"
	}
	w := d.NewApplication(nil)
	w.Width, w.Height = 165, 42
	w.arrange()
	input := w.InputRect
	var outputs [8]Rect
	for i := range outputs {
		outputs[i] = w.Panes[i].Rect
	}
	empty := outputs[2]
	empty.Y, empty.H = outputs[7].Y, outputs[7].H

	w.SetFocus(Focus{Kind: "output", Slot: 7})
	w.action("+")
	w.arrange()
	if w.Settings.Count != 9 || w.Panes[8].Rect != empty {
		t.Fatalf("ninth pane = %+v, want %+v", w.Panes[8].Rect, empty)
	}
	if w.InputRect != input {
		t.Fatalf("input moved from %+v to %+v", input, w.InputRect)
	}
	for i, want := range outputs {
		if got := w.Panes[i].Rect; got != want {
			t.Fatalf("output %d moved from %+v to %+v", i+1, want, got)
		}
	}

	w.action("+")
	w.arrange()
	if w.Settings.Count != 10 || w.Panes[9].Rect.W == 0 || w.InputRect == input {
		t.Fatal("grid did not reflow to fit the tenth output")
	}
	w.action("X")
	w.arrange()
	if w.Settings.Count != 9 || w.InputRect != input || w.Panes[8].Rect != empty {
		t.Fatal("removing the tenth output did not restore the nine-output grid")
	}
}

func TestGridRestoresFourOutputsAfterRemoval(t *testing.T) {
	w := layoutWorkspace()
	w.Width, w.Height = 174, 45
	w.Settings.Count = 4
	w.arrange()
	input := w.InputRect
	var outputs [4]Rect
	for i := range outputs {
		outputs[i] = w.Panes[i].Rect
	}
	if outputs[2].Y <= outputs[0].Y || outputs[2].X != outputs[0].X {
		t.Fatal("expected a two-by-two output grid")
	}

	w.SetFocus(Focus{Kind: "output", Slot: 3})
	w.action("+")
	w.arrange()
	if w.Settings.Count != 5 || w.Panes[2].Rect.Y != outputs[0].Y {
		t.Fatal("expected the five-output grid to have three columns")
	}

	w.action("X")
	w.arrange()
	if w.Settings.Count != 4 || w.InputRect != input {
		t.Fatal("removing the fifth output did not restore the input pane width")
	}
	for i, want := range outputs {
		if got := w.Panes[i].Rect; got != want {
			t.Fatalf("output %d rectangle = %+v, want %+v", i+1, got, want)
		}
	}
}

func TestMaximizePaneRestoresLayout(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Count = 3
	w.Settings.Layout = "grid"
	w.Sidebar = "global"
	targets := []Focus{{Kind: "input"}, {Kind: "output", Slot: 1}, {Kind: "side"}}
	for _, target := range targets {
		w.SetFocus(target)
		w.arrange()
		input, side := w.InputRect, w.SideRect
		output := [6]Rect{}
		for i := range w.Panes {
			output[i] = w.Panes[i].Rect
		}
		w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
		expected := Rect{X: 0, Y: 1, W: w.Width, H: w.Height - 2}
		switch target.Kind {
		case "input":
			if w.InputRect != expected || w.SideRect.W == 0 {
				t.Fatal("input not maximized")
			}
		case "output":
			if w.Panes[1].Rect != expected || w.InputRect.W != 0 {
				t.Fatal("output not maximized")
			}
		case "side":
			if w.SideRect != expected {
				t.Fatal("sidebar not maximized")
			}
		}
		if w.Settings.Layout != "grid" {
			t.Fatal("maximize changed saved layout")
		}
		w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
		if w.InputRect != input || w.SideRect != side {
			t.Fatal("layout not restored")
		}
		for i := range w.Panes {
			if w.Panes[i].Rect != output[i] {
				t.Fatal("output layout not restored")
			}
		}
	}
	w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
	w.Handle(event.Key{Code: event.KeyEscape})
	if w.Maximized || w.Sidebar != "global" {
		t.Fatal("Esc should restore layout before closing sidebar")
	}
}

func TestConditionalScrollbar(t *testing.T) {
	if got := Scrollbar("short", 20, 5, 0, 1); got != "short" {
		t.Fatal("short content should not have a scrollbar")
	}
	top := strings.Split(PlainText(Scrollbar("content", 20, 5, 0, 20)), "\n")
	bottom := strings.Split(PlainText(Scrollbar("content", 20, 5, 15, 20)), "\n")
	if !strings.HasSuffix(top[0], "┃") || !strings.HasSuffix(bottom[4], "┃") {
		t.Fatal("scrollbar thumb does not follow position")
	}
	for _, line := range top {
		if DisplayWidth(line) != 20 {
			t.Fatal("scrollbar exceeds pane width")
		}
	}
}

func TestHomeAndEndScrollFocusedPane(t *testing.T) {
	w := layoutWorkspace()
	w.Width, w.Height = 90, 20
	w.Settings.Count = 2
	w.arrange()
	text := "FIRST LINE\n" + strings.Repeat("A long wrapped line "+strings.Repeat("word ", 16)+"\n", 30) + "LAST LINE"
	w.Input.SetValue(text)
	w.Input.GotoTop()
	for _, key := range []event.Key{
		{Code: event.KeyPgDown}, {Code: event.KeyPgUp},
		{Code: event.KeyEnd}, {Code: event.KeyHome},
	} {
		w.Handle(key)
		start := w.Input.PositionAt(0, 0)
		if w.Input.Line() != start.Row || w.Input.Column() != start.Col || w.Input.Value() != text {
			t.Fatalf("%s left the cursor at %d:%d, want %+v at the top of the page",
				key.String(), w.Input.Line(), w.Input.Column(), start)
		}
	}
	w.Handle(event.Key{Code: event.KeyEnd})
	if !strings.Contains(PlainText(w.Input.View()), "LAST LINE") || w.Input.Line() == 0 {
		t.Fatal("End did not reveal the last input line and move the cursor onto that page")
	}
	w.Handle(event.Key{Code: event.KeyHome})
	if offset, _ := w.Input.ScrollPosition(); offset != 0 || w.Input.Value() != text {
		t.Fatal("Home did not scroll unchanged input to the top")
	}

	w.Panes[1].SetContent(text)
	w.SetFocus(Focus{Kind: "output", Slot: 1})
	w.Handle(event.Key{Code: event.KeyEnd})
	if !w.Panes[1].View.AtBottom() || !strings.Contains(w.Panes[1].View.View(), "LAST LINE") {
		t.Fatal("End did not reveal the last output line")
	}
	w.Handle(event.Key{Code: event.KeyHome})
	if !w.Panes[1].View.AtTop() || !strings.Contains(w.Panes[1].View.View(), "FIRST LINE") {
		t.Fatal("Home did not reveal the first output line")
	}
}

func TestWrappedOutputScrollsToEnd(t *testing.T) {
	w := layoutWorkspace()
	w.Width, w.Height = 90, 20
	w.arrange()
	p := &w.Panes[0]
	raw := strings.Repeat("event: "+strings.Repeat("long value ", 12)+"\n", 30) + "STREAM-END"
	p.SetContent(raw)
	if p.View.TotalLineCount() <= 31 {
		t.Fatal("wrapped rows not counted for scrolling")
	}
	p.View.GotoBottom()
	if !strings.Contains(p.View.View(), "STREAM-END") {
		t.Fatal("last event inaccessible")
	}
	w.Width = 150
	w.arrange()
	p.View.GotoBottom()
	if !strings.Contains(p.View.View(), "STREAM-END") || p.Raw != raw {
		t.Fatal("resize lost final event or changed raw output")
	}
}

func TestOutputTabDisplay(t *testing.T) {
	w := layoutWorkspace()
	p := &w.Panes[0]
	p.View.SetWidth(20)
	p.View.SetHeight(5)
	raw := "a:\n\tb:\n\t\tc: 1\n"
	p.SetContent(raw)
	view := PlainText(p.View.View())
	if !strings.Contains(view, "⟶ b:") || !strings.Contains(view, "⟶ ⟶ c: 1") {
		t.Fatal("missing output tab markers", view)
	}
	p.View.SetWidth(5)
	p.SetContent(p.Raw)
	if p.Raw != raw {
		t.Fatal("display modified raw output")
	}
	for line := range strings.SplitSeq(p.View.View(), "\n") {
		if DisplayWidth(line) > 5 {
			t.Fatal("expanded tabs exceeded viewport width", line)
		}
	}
	w.SetFocus(Focus{Kind: "output"})
	w.Handle(event.Key{Code: 'g', Mod: event.ModCtrl})
	if w.Input.Value() != raw {
		t.Fatal("copy to input lost literal tabs")
	}
}

func TestTabTraversesAllOutputs(t *testing.T) {
	for _, key := range []event.Key{{Code: event.KeyTab}, {Code: event.KeyTab, Mod: event.ModShift}} {
		w := layoutWorkspace()
		w.Settings.Count = 3
		w.Input.SetValue("keep input")
		w.SetFocus(Focus{Kind: "input"})
		seen := map[int]bool{}
		for i := 0; i < len(w.Targets()); i++ {
			w.Handle(key)
			if w.Focus.Kind == "output" {
				seen[w.Focus.Slot] = true
			}
		}
		if len(seen) != 3 || w.Focus.Kind != "input" {
			t.Fatal("Tab did not cycle through every output", seen, w.Focus)
		}
		if w.Input.Value() != "keep input" {
			t.Fatal("Tab changed input")
		}
	}
}

func TestPhoneMaximizeFocusedPane(t *testing.T) {
	for _, orientation := range []string{"portrait", "landscape"} {
		t.Run(orientation, func(t *testing.T) {
			w := layoutWorkspace()
			w.Settings.Count = 3
			w.Browser = true
			w.Orientation = func() string { return orientation }
			for _, focus := range []Focus{{Kind: "input"}, {Kind: "output", Slot: 2}} {
				w.SetFocus(focus)
				w.arrange()
				input, output := w.InputRect, w.Panes[2].Rect
				w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
				full := Rect{X: 0, Y: 1, W: w.Width, H: w.Height - 2}
				if focus.Kind == "input" {
					if w.InputRect != full || w.Panes[2].Rect.W != 0 {
						t.Fatal("input did not maximize")
					}
				} else if w.Panes[2].Rect != full || w.InputRect.W != 0 {
					t.Fatal("output did not maximize")
				}
				w.Handle(event.Key{Code: 'x', Mod: event.ModCtrl})
				if w.InputRect != input || w.Panes[2].Rect != output {
					t.Fatal("phone layout was not restored")
				}
			}
		})
	}
}

func TestWidthAwarePaneResizes(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Layout = "columns"
	w.Definition.Command.WidthFlag = "--width"
	w.SetRunner(func(_ context.Context, _ int, input string, args []string) (string, error) {
		return input + " " + strings.Join(args, " "), nil
	})
	w.arrange()
	w.SetFocus(Focus{Kind: "output"})
	w.Input.SetValue("original")
	p := &w.Panes[0]
	initial := w.RunPane(0)
	if result := initial().(Result); !w.ApplyResult(result) || !strings.Contains(p.Raw, "--width "+strconv.Itoa(p.View.Width())) {
		t.Fatal("initial run did not use the visible width", p.Raw)
	}
	width := p.View.Width()
	w.Input.SetValue("edited")
	w.InputChanged()
	toggle := event.Key{Code: 'x', Mod: event.ModCtrl}
	w.Handle(toggle)
	if p.pending == nil || p.pending.width <= width || p.pending.input != "original" || p.Status != "Stale" {
		t.Fatal("maximize should reformat the previous result", p.pending)
	}
	obsolete := Result{Slot: 0, Generation: p.Generation, Text: "obsolete"}
	w.Handle(toggle)
	if p.pending == nil || p.pending.width != width || w.ApplyResult(obsolete) {
		t.Fatal("restore should supersede the maximized run")
	}
	w.Handle(event.Size{Width: 200, Height: 30})
	if p.pending.width != p.View.Width() || p.pending.width == width {
		t.Fatal("terminal resize did not update the formatting width")
	}
}

func TestOutputWidthLimit(t *testing.T) {
	p := Pane{maxWidth: 80, View: NewOutputView(138, 10)}
	raw := strings.Repeat("x", 100)
	p.SetContent(raw)
	for _, width := range []int{44, 138} {
		p.Rect = Rect{W: width + 3, H: 10}
		p.resize()
		want := min(width, 80)
		first, _, _ := strings.Cut(p.View.View(), "\n")
		if p.contentWidth() != want || len(strings.TrimSpace(first)) != want || p.Raw != raw {
			t.Fatalf("incorrect wrap at %d: %q", width, first)
		}
	}
}

func TestWorkspaceStatusHint(t *testing.T) {
	const defaultHint = "Use Mouse or Tab key to navigate. Ctrl-H for Help."
	const customHint = "Press Ctrl-H for 助け"
	empty := ""
	custom := customHint
	for _, tc := range []struct {
		name   string
		width  int
		phone  string
		hint   *string
		wanted string
	}{
		{"default", 100, "", nil, defaultHint},
		{"custom", 100, "", &custom, customHint},
		{"disabled", 100, "", &empty, ""},
		{"narrow", 50, "", nil, ""},
		{"phone", 100, "landscape", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := layoutWorkspace()
			w.Width = tc.width
			w.Definition.StatusHint = tc.hint
			w.Browser = tc.phone != ""
			w.Orientation = func() string { return tc.phone }
			w.arrange()
			screen := strings.Split(w.Screen().Content, "\n")
			line := ansi.Strip(screen[len(screen)-1])
			want := "Ready"
			if tc.wanted != "" {
				want += strings.Repeat(" ", tc.width-DisplayWidth(want)-DisplayWidth(tc.wanted)) + tc.wanted
			}
			if got := strings.TrimRight(line, " "); got != want {
				t.Fatalf("footer = %q, want %q", got, want)
			}
		})
	}
}
