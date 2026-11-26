package window

import (
	"testing"
	"time"
)

func TestLongPressFires(t *testing.T) {
	g := newGestureRecognizer()
	t0 := time.Now()
	g.onTouchDown(100, 100, t0)
	if g.shouldLongPress(t0.Add(100 * time.Millisecond)) {
		t.Fatal("long-press fired too early")
	}
	if !g.shouldLongPress(t0.Add(600 * time.Millisecond)) {
		t.Fatal("long-press did not fire after 600ms hold")
	}
	g.markLongPressFired()
	if g.shouldLongPress(t0.Add(900 * time.Millisecond)) {
		t.Fatal("long-press fired twice")
	}
}

func TestLongPressCancelledByMove(t *testing.T) {
	g := newGestureRecognizer()
	t0 := time.Now()
	g.onTouchDown(100, 100, t0)
	// Move 2px at 100ms — within slop, jitter does not cancel.
	if g.onTouchMove(102, 100, t0.Add(100*time.Millisecond)) {
		t.Fatal("2px move should not cancel")
	}
	if !g.shouldLongPress(t0.Add(600 * time.Millisecond)) {
		t.Fatal("long-press should survive jitter within slop")
	}
	// Move 20px — beyond slop.
	if !g.onTouchMove(120, 100, t0.Add(200*time.Millisecond)) {
		t.Fatal("20px move should report cancellation")
	}
	if g.shouldLongPress(t0.Add(900 * time.Millisecond)) {
		t.Fatal("long-press fired after big movement")
	}
}

func TestFlingVelocityAndThreshold(t *testing.T) {
	g := newGestureRecognizer()
	t0 := time.Now()
	g.onTouchDown(100, 300, t0)
	// Flick upward: 300px in 0.3s → ~1000 px/s smoothed.
	for i := 1; i <= 3; i++ {
		g.onTouchMove(100, 300-100*float32(i), t0.Add(time.Duration(i)*100*time.Millisecond))
	}
	vel := g.onTouchUp(t0.Add(300 * time.Millisecond))
	if vel > -FlingStartVel {
		t.Fatalf("release velocity %v below fling threshold", vel)
	}
	g.startFling(vel, 100, 0)
	if !g.fling.active {
		t.Fatal("fling not active after fast release")
	}
	// Momentum decays: successive ticks shrink and eventually stop.
	total := float32(0)
	for i := 0; i < 600 && g.fling.active; i++ {
		total += g.tickFling(1.0 / 60.0)
	}
	if g.fling.active {
		t.Fatal("fling never stopped")
	}
	// Finger moved up → velocity negative → wheel deltas negative
	// (matches OnMouseWheel's ScrollBy(-dy*24) scrolling forward).
	if total > 0 {
		t.Fatalf("upward fling produced positive wheel deltas: %v", total)
	}
}

func TestFlingSlowReleaseDoesNotStart(t *testing.T) {
	g := newGestureRecognizer()
	g.startFling(100, 0, 0) // below FlingStartVel
	if g.fling.active {
		t.Fatal("slow release started a fling")
	}
}

func TestNewTouchStopsFling(t *testing.T) {
	g := newGestureRecognizer()
	g.startFling(-1000, 0, 0)
	if !g.fling.active {
		t.Fatal("fling should be active")
	}
	if !g.onTouchDown(50, 50, time.Now()) {
		t.Fatal("touch down did not report fling stop")
	}
	if g.fling.active {
		t.Fatal("fling still active after new touch")
	}
}
