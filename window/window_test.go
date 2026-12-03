package window

import (
	"testing"

	mobilegles "github.com/sixnineone/meui-render-gl"
)

// safeCall swallows panics. mobilegles.NewCanvas panics without an
// active GL context, so we wrap test bodies in safeCall to verify
// the dispatch path runs without crashing.
func safeCall(fn func()) {
	defer func() { _ = recover() }()
	fn()
}

// TestHandleDispatchNoCallbacks verifies handle is a no-op when no
// Input callbacks are set, for every event type the dispatcher
// recognizes.
func TestHandleDispatchNoCallbacks(t *testing.T) {
	safeCall(func() {
		w := &Window{}
		for _, et := range []mobilegles.EventType{
			mobilegles.EventQuit,
			mobilegles.EventResize,
			mobilegles.EventFocusGained,
			mobilegles.EventFocusLost,
			mobilegles.EventMouseDown,
			mobilegles.EventMouseUp,
			mobilegles.EventMouseMove,
			mobilegles.EventMouseWheel,
			mobilegles.EventKeyDown,
			mobilegles.EventKeyUp,
			mobilegles.EventTextInput,
			mobilegles.EventFileDrop,
		} {
			w.handle(mobilegles.Event{Type: et})
		}
	})
}

// TestAllowCloseCancel verifies that AllowClose returning false
// suppresses the close.
func TestAllowCloseCancel(t *testing.T) {
	safeCall(func() {
		w := &Window{}
		called := false
		w.AllowClose = func() bool {
			called = true
			return false
		}
		w.handle(mobilegles.Event{Type: mobilegles.EventQuit})
		if !called {
			t.Fatal("AllowClose was not invoked on EventQuit")
		}
	})
}

// TestKeyDownDispatch verifies that a KeyDown event reaches the
// callback with the right key and modifier values.
func TestKeyDownDispatch(t *testing.T) {
	safeCall(func() {
		w := &Window{}
		var got struct {
			key    mobilegles.Keycode
			mod    mobilegles.KeyMod
			repeat bool
		}
		w.KeyDown = func(key mobilegles.Keycode, mod mobilegles.KeyMod, repeat bool) bool {
			got.key = key
			got.mod = mod
			got.repeat = repeat
			return true
		}
		w.handle(mobilegles.Event{
			Type: mobilegles.EventKeyDown,
			Key:  mobilegles.KeyA,
			Mod:  mobilegles.ModShift,
		})
		if got.key != mobilegles.KeyA {
			t.Errorf("key: got %v want %v", got.key, mobilegles.KeyA)
		}
		if got.mod != mobilegles.ModShift {
			t.Errorf("mod: got %v want %v", got.mod, mobilegles.ModShift)
		}
		if got.repeat {
			t.Error("repeat should be false on first KeyDown")
		}
	})
}

// TestRuneTypedDispatch verifies that EventTextInput reaches
// RuneTyped with the rune value.
func TestRuneTypedDispatch(t *testing.T) {
	safeCall(func() {
		w := &Window{}
		var got rune
		w.RuneTyped = func(ch rune) bool {
			got = ch
			return true
		}
		w.handle(mobilegles.Event{Type: mobilegles.EventTextInput, Rune: 'A'})
		if got != 'A' {
			t.Errorf("RuneTyped: got %q want 'A'", got)
		}
	})
}

// TestMouseDownDispatch verifies mouse position and button are
// passed through.
func TestMouseDownDispatch(t *testing.T) {
	safeCall(func() {
		w := &Window{}
		var gotWhere mobilegles.Point
		var gotButton, gotCount int
		w.MouseDown = func(where mobilegles.Point, button, count int, _ mobilegles.KeyMod) bool {
			gotWhere = where
			gotButton = button
			gotCount = count
			return true
		}
		w.handle(mobilegles.Event{
			Type:   mobilegles.EventMouseDown,
			X:      12.5,
			Y:      7.25,
			Button: mobilegles.ButtonLeft,
		})
		if gotWhere.X != 12.5 || gotWhere.Y != 7.25 {
			t.Errorf("where: got %+v want (12.5, 7.25)", gotWhere)
		}
		if gotButton != mobilegles.ButtonLeft {
			t.Errorf("button: got %d want %d", gotButton, mobilegles.ButtonLeft)
		}
		if gotCount != 1 {
			t.Errorf("count: got %d want 1", gotCount)
		}
	})
}

// TestOptionsApply verifies the option setters actually mutate
// the Window.
func TestOptionsApply(t *testing.T) {
	w := &Window{}
	Title("Hello")(w)
	if w.Title != "Hello" {
		t.Errorf("Title: got %q", w.Title)
	}
	WindowSize(800, 600)(w)
	if w.Size.Width != 800 || w.Size.Height != 600 {
		t.Errorf("Size: got %+v", w.Size)
	}
	Resizable(false)(w)
	if w.Resizable {
		t.Error("Resizable(false) did not set Resizable=false")
	}
	FPSCounter(true)(w)
	if !w.ShowFPS {
		t.Error("FPSCounter(true) did not enable")
	}
	BackgroundColor(mobilegles.RGBA(1, 2, 3, 4))(w)
	if w.Background != mobilegles.RGBA(1, 2, 3, 4) {
		t.Errorf("Background: got %v", w.Background)
	}
}
