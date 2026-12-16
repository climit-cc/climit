package climit

import (
	"strings"
	"testing"

	"github.com/climit-cc/climit/event"
)

func TestHoverTipIgnoresEarlierTargets(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Mouse = true
	w.Input.SetValue("an edit")
	w.arrange()
	hover := func(action string) Command {
		t.Helper()
		r := w.InputRect
		p := event.Pointer{Y: r.Y + 1, Kind: event.Motion}
		w.inputControls().each(r.W, func(x int, _, name string, enabled bool) {
			if name == action && enabled {
				p.X = r.X + 1 + x
			}
		})
		return w.Handle(p)
	}
	header := func() string {
		return strings.SplitN(PlainText(w.Screen().Content), "\n", 2)[0]
	}

	if hover("undo") == nil || strings.Contains(header(), "Undo.") {
		t.Fatal("Undo hover should wait before displaying a tip")
	}
	undo := hoverTipTick(w.hoverTip.generation)
	if hover("undo") != nil || uint64(undo) != w.hoverTip.generation {
		t.Fatal("movement on the same button restarted the delay")
	}
	if hover("clear") == nil {
		t.Fatal("changing buttons did not start a new delay")
	}
	clear := hoverTipTick(w.hoverTip.generation)
	w.Handle(undo)
	if strings.Contains(header(), "Clear input") || strings.Contains(header(), "Undo.") {
		t.Fatal("an earlier hover displayed a tip")
	}
	w.Handle(clear)
	if !strings.Contains(header(), "Clear input") {
		t.Fatal("tip did not appear in the top bar")
	}
	w.Notice.Show("Action notice")
	if line := header(); !strings.Contains(line, "Action notice") || strings.Contains(line, "Clear input") {
		t.Fatal("tip displaced an action notice")
	}
	w.Notice.Text = ""
	w.Handle(event.Pointer{X: w.InputRect.X + 2, Y: w.InputRect.Y + 2, Kind: event.Motion})
	w.Handle(clear)
	if strings.Contains(header(), "Clear input") {
		t.Fatal("tip remained visible after moving off the button")
	}

	for _, control := range []struct {
		x, y int
		tip  string
	}{
		{w.InputRect.X + w.InputRect.W - 8, w.InputRect.Y + 1, "Redo. Hold to repeat (inactive)"},
		{w.Panes[0].Rect.X + 1 + controlStart(w.Panes[0].Rect.W) + 6,
			w.Panes[0].Rect.Y + 1, "Close output pane (inactive)"},
	} {
		p := event.Pointer{X: control.x, Y: control.y, Kind: event.Motion}
		if w.Handle(p) == nil || w.pointerHovered() {
			t.Fatalf("disabled button did not schedule a tip without a clickable cursor: %s", control.tip)
		}
		w.Handle(hoverTipTick(w.hoverTip.generation))
		if !strings.Contains(header(), control.tip) {
			t.Fatalf("missing tip %q", control.tip)
		}
	}
}
