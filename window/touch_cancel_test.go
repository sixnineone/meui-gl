package window

import (
	"testing"
	"time"

	mobilegles "github.com/sixnineone/meui-render-gl"
)

func TestTouchCancelSuppressesMouseUpAndFling(t *testing.T) {
	w := &Window{}
	downs, ups := 0, 0
	cancels := 0
	w.OnMouseDown = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		downs++
		return true
	}
	w.OnMouseUp = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		ups++
		return true
	}
	w.OnTouchCancel = func() bool {
		cancels++
		return true
	}
	w.gest = newGestureRecognizer()
	w.handle(mobilegles.Event{Type: mobilegles.EventTouchDown, X: 40, Y: 60})
	if downs != 1 || !w.touchActive {
		t.Fatalf("touch down did not reach mouse path: downs=%d active=%v", downs, w.touchActive)
	}
	w.handle(mobilegles.Event{Type: mobilegles.EventTouchCancel, X: 40, Y: 60})
	if cancels != 1 {
		t.Fatalf("cancel callback=%d", cancels)
	}
	if w.touchActive {
		t.Fatal("touch still active after cancel")
	}
	if ups != 0 {
		t.Fatalf("cancel emitted mouse up: %d", ups)
	}
	if w.gest.fling.active {
		t.Fatal("cancel started or left a fling")
	}
}

func TestTouchLongPressIssuesRightClick(t *testing.T) {
	w := &Window{}
	rights := 0
	w.OnMouseDown = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		if button == int(mobilegles.ButtonRight) {
			rights++
		}
		return true
	}
	w.OnMouseUp = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		return true
	}
	w.gest = newGestureRecognizer()
	w.handle(mobilegles.Event{Type: mobilegles.EventTouchDown, X: 40, Y: 60})
	w.gest.st.downTime = time.Now().Add(-LongPressDelay - time.Millisecond)
	w.tickGestures(time.Now())
	if rights != 1 {
		t.Fatalf("long press did not issue a right click: %d", rights)
	}
}
