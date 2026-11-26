package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

// TestInsetsFromSafeArea pins the arithmetic that moves every widget at once.
//
// The two defensive cases are the ones worth having: a safe area that does not
// fit the window must not become a NEGATIVE inset (which would grow the content
// past the window and shift every hit target the wrong way), and an area that
// leaves nothing must fall back to "no information" rather than a zero-sized
// layout.
func TestInsetsFromSafeArea(t *testing.T) {
	cases := []struct {
		name                     string
		wpx, hpx, sx, sy, sw, sh int32
		want                     platform.Insets
	}{
		{
			name: "whole window is safe: a desktop, or a phone without a cutout",
			wpx:  320, hpx: 640, sx: 0, sy: 0, sw: 320, sh: 640,
			want: platform.Insets{},
		},
		{
			name: "a status bar at the top",
			wpx:  320, hpx: 640, sx: 0, sy: 24, sw: 320, sh: 616,
			want: platform.Insets{Top: 24},
		},
		{
			name: "a cutout on the left, which is what landscape gives you",
			wpx:  640, hpx: 320, sx: 40, sy: 0, sw: 600, sh: 320,
			want: platform.Insets{Left: 40},
		},
		{
			name: "a gesture bar at the bottom",
			wpx:  320, hpx: 640, sx: 0, sy: 0, sw: 320, sh: 616,
			want: platform.Insets{Bottom: 24},
		},
		{
			name: "all four: a cutout inside a safe area",
			wpx:  320, hpx: 640, sx: 8, sy: 24, sw: 300, sh: 592,
			want: platform.Insets{Left: 8, Top: 24, Right: 12, Bottom: 24},
		},
		{
			name: "a safe area LARGER than the window must clamp, not go negative",
			wpx:  320, hpx: 640, sx: -10, sy: -5, sw: 400, sh: 700,
			want: platform.Insets{},
		},
		{
			name: "an area that leaves nothing is no information, not a zero layout",
			wpx:  320, hpx: 640, sx: 200, sy: 0, sw: 200, sh: 640,
			want: platform.Insets{},
		},
		{
			name: "no window size is no information",
			wpx:  0, hpx: 0, sx: 0, sy: 10, sw: 0, sh: 0,
			want: platform.Insets{},
		},
	}
	for _, c := range cases {
		got := insetsFromSafeArea(c.wpx, c.hpx, c.sx, c.sy, c.sw, c.sh)
		if got != c.want {
			t.Errorf("%s: insetsFromSafeArea = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestWithKeyboardInsetKeepsTheKeyboardOutOfTheContentRect is the contract that makes
// Insets.Keyboard usable: the keyboard is REPORTED, not folded into Bottom, so the
// content does not silently shrink by the IME's height. An app that wants to lift its
// own bar reads Keyboard and does so; an app that wants to draw behind the keyboard
// needs Bottom to still mean the safe area.
func TestWithKeyboardInsetKeepsTheKeyboardOutOfTheContentRect(t *testing.T) {
	saved := keyboardInsetFn
	t.Cleanup(func() { keyboardInsetFn = saved })

	base := platform.Insets{Top: 24, Bottom: 32, Left: 30, Right: 30}

	// No backend installed (a desktop): the keyboard stays zero.
	keyboardInsetFn = nil
	if got := withKeyboardInset(base); got != base {
		t.Errorf("with no hook: %+v, want the input unchanged %+v", got, base)
	}

	// A mobile backend with the keyboard up.
	keyboardInsetFn = func() float32 { return 288 }
	got := withKeyboardInset(base)
	if got.Keyboard != 288 {
		t.Errorf("Keyboard = %v, want 288", got.Keyboard)
	}
	if got.Bottom != base.Bottom || got.Top != base.Top || got.Left != base.Left || got.Right != base.Right {
		t.Errorf("the keyboard changed the safe area: %+v, want the safe-area fields of %+v", got, base)
	}

	// And a backend that reports the keyboard is down.
	keyboardInsetFn = func() float32 { return 0 }
	if got := withKeyboardInset(base); got.Keyboard != 0 {
		t.Errorf("a down keyboard reported %v, want 0", got.Keyboard)
	}
}
