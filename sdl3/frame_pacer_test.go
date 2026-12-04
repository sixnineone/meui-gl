package sdl3

import (
	"testing"
	"time"
)

func TestFramePacerInterval(t *testing.T) {
	p := newFramePacer(60)
	if p == nil || p.interval != time.Second/60 {
		t.Fatalf("pacer = %#v, want 60 Hz", p)
	}
	if newFramePacer(0) != nil {
		t.Fatal("0 fps should disable pacing")
	}
}

func TestFramePacerEnv(t *testing.T) {
	t.Setenv("MEUI_FPS", "0")
	if p := newFramePacerFromEnv(); p != nil {
		t.Fatal("MEUI_FPS=0 should disable pacing")
	}
	t.Setenv("MEUI_FPS", "nonsense")
	if p := newFramePacerFromEnv(); p == nil || p.interval != time.Second/60 {
		t.Fatal("invalid MEUI_FPS should fall back to 60")
	}
	t.Setenv("MEUI_FPS", "120")
	if p := newFramePacerFromEnv(); p == nil || p.interval != time.Second/120 {
		t.Fatal("MEUI_FPS=120 not honored")
	}
}

func TestFramePacerWaitDoesNotDriftForward(t *testing.T) {
	p := newFramePacer(1000) // 1ms; keep the test fast
	start := time.Now()
	p.Wait(start)
	first := p.next
	p.Wait(start)
	if p.next.Before(first) {
		t.Fatalf("pacer deadline moved backwards: %v -> %v", first, p.next)
	}
}

func TestVSyncDisablesDefaultPacer(t *testing.T) {
	t.Setenv("MEUI_FPS", "")
	t.Setenv("MEUI_VSYNC", "1")
	if p := newFramePacerFromEnv(); p != nil {
		t.Fatal("explicit vsync should let swap be the frame clock")
	}
	t.Setenv("MEUI_FPS", "30")
	if p := newFramePacerFromEnv(); p == nil || p.interval != time.Second/30 {
		t.Fatal("explicit MEUI_FPS should override the vsync default")
	}
}
