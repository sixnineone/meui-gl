package sdl3

// keyboard_test.go — the ADAPTER's half of the keyboard: what the SDL3 host does with a raw key before
// (and after) the toolkit sees it.
//
// The defect these pin is an ORDER, and order is invisible in a widget test: the toolkit's own tests
// call meui.Window.HandleEvent directly, so they never see the adapter that sits in front of it.

import (
	"testing"

	"github.com/sixnineone/meui/keymap"
	"github.com/sixnineone/meui/platform"
	mobilegles "github.com/sixnineone/meui-render-gl"
)

// TestTheKeyReachesTheToolkitBeforeTheKeymapActs: Escape is bound to window.close in the keymap. The
// adapter used to run the keymap FIRST and close the window, so a dialog, a dropdown or a drag never
// got the Escape — the toolkit's layer-dismiss and drag-cancel could not run in a desktop app at all.
//
// The assertion is behavioural: `deliver` claiming the key must stop the policy dead. If the adapter
// closed the window instead, this test dereferences a nil backend and fails loudly.
func TestTheKeyReachesTheToolkitBeforeTheKeymapActs(t *testing.T) {
	w := &Window{} // no SDL backend: reaching Close would panic, which is the point

	var delivered *platform.Event
	consumed := w.dispatchKeyDown(mobilegles.KeyEscape, 0, false, func(ev *platform.Event) bool {
		delivered = ev
		return true // a dialog took it
	})

	if !consumed {
		t.Error("the adapter reports the key unhandled although the toolkit consumed it")
	}
	if delivered == nil {
		t.Fatal("the key was never delivered to the toolkit")
	}
	if delivered.Type != platform.EventKeyDown || delivered.Key != platform.KeyEscape {
		t.Errorf("the toolkit received %v/%v, want a key-down of Escape", delivered.Type, delivered.Key)
	}
	has := false
	for _, a := range delivered.Actions {
		if a == keymap.ActionCloseWindow {
			has = true
		}
	}
	if !has {
		t.Errorf("the event does not carry the keymap's window.close action: %v", delivered.Actions)
	}
}

// TestAHeldEscapeDoesNotReFireTheCommand: a held key is one command. The repeats must not reach the
// keymap's Close either — and, again, reaching it would panic on the absent backend.
func TestAHeldEscapeDoesNotReFireTheCommand(t *testing.T) {
	w := &Window{}
	if w.dispatchKeyDown(mobilegles.KeyEscape, 0, true, func(*platform.Event) bool {
		return false // nothing wanted it
	}) {
		t.Error("a REPEATED Escape was reported as handled")
	}
}

// TestARepeatReachesTheToolkitFlagged: the repeat flag has to survive the adapter, or every held key
// arrives as a fresh press and the toolkit's repeat contract is dead.
func TestARepeatReachesTheToolkitFlagged(t *testing.T) {
	w := &Window{}
	var delivered *platform.Event
	w.dispatchKeyDown(mobilegles.KeyBackspace, 0, true, func(ev *platform.Event) bool {
		delivered = ev
		return true
	})
	if delivered == nil || !delivered.Repeat {
		t.Error("the adapter dropped the repeat flag on the way to the toolkit")
	}
}
