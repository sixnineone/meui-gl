package window

import (
	"testing"

	mobilegles "github.com/sixnineone/meui-render-gl"
)

func TestSyntheticMouseHookFires(t *testing.T) {
	w := &Window{gest: newGestureRecognizer()}
	called := 0
	w.OnSyntheticMouse = func() { called++ }
	w.handle(mobilegles.Event{Type: mobilegles.EventTouchDown, X: 10, Y: 10})
	if called == 0 {
		t.Fatal("OnSyntheticMouse not called for touch down")
	}
	w.handle(mobilegles.Event{Type: mobilegles.EventTouchMove, X: 12, Y: 12})
	if called < 2 {
		t.Fatalf("OnSyntheticMouse called %d times, want >=2 after move", called)
	}
}
