package climit

import (
	"testing"

	"github.com/climit-cc/climit/event"
)

func TestHistoryButtonHold(t *testing.T) {
	w := layoutWorkspace()
	w.Settings.Mouse = true
	w.Bindings.Changed = func() Command { return nil }
	w.Input.ResetHistory()
	for _, text := range []string{"one", "two", "three", "four"} {
		w.Input.SetValue(text)
	}
	w.arrange()

	press := func(action string) event.Pointer {
		t.Helper()
		p := event.Pointer{Y: w.InputRect.Y + 1, Button: event.Left, Kind: event.Press}
		w.inputControls().each(w.InputRect.W, func(x int, _, name string, enabled bool) {
			if name == action && enabled {
				p.X = w.InputRect.X + 1 + x
			}
		})
		if w.Handle(p) == nil {
			t.Fatalf("pressing %s did not schedule a repeat", action)
		}
		return p
	}
	expectInput := func(want string) {
		t.Helper()
		if got := w.Input.Value(); got != want {
			t.Fatalf("input = %q, want %q", got, want)
		}
	}

	p := press("undo")
	expectInput("three")
	undoTick := historyRepeatTick(w.heldHistory.generation)
	w.Handle(undoTick)
	expectInput("two")
	p.Kind = event.Release
	w.Handle(p)
	w.Handle(undoTick)
	expectInput("two")

	press("redo")
	expectInput("three")
	w.Handle(undoTick)
	expectInput("three")
	redoTick := historyRepeatTick(w.heldHistory.generation)
	if w.Handle(redoTick) != nil || w.heldHistory.action != "" {
		t.Fatal("redo queued another repeat after exhausting history")
	}
	expectInput("four")

	w.SetFocus(Focus{Kind: "undo"})
	for range 5 {
		w.Handle(event.Key{Code: event.KeyEnter})
	}
	expectInput("")
	if w.Focus.Kind != "undo" {
		t.Fatal("held Enter moved focus off the Undo button")
	}
}
