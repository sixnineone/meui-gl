package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

func TestSafeInsetsAreLogical(t *testing.T) {
	oldScale, oldSafe := windowScaleFn, safeInsetsFn
	t.Cleanup(func() { windowScaleFn, safeInsetsFn = oldScale, oldSafe })

	windowScaleFn = func() float32 { return 2.625 }
	safeInsetsFn = func() (platform.Insets, bool) {
		return platform.Insets{Top: 128, Right: 0, Bottom: 84, Left: 0}, true
	}
	w := &Window{}
	got := w.safeInsets(1080, 2400)
	want := platform.Insets{Top: 128 / 2.625, Bottom: 84 / 2.625}
	if got.Top != want.Top || got.Bottom != want.Bottom || got.Left != 0 || got.Right != 0 {
		t.Fatalf("safeInsets = %+v, want %+v", got, want)
	}
}

func TestSafeInsetsUnscaledOnDesktop(t *testing.T) {
	oldScale, oldSafe := windowScaleFn, safeInsetsFn
	t.Cleanup(func() { windowScaleFn, safeInsetsFn = oldScale, oldSafe })

	windowScaleFn = func() float32 { return 1 }
	safeInsetsFn = func() (platform.Insets, bool) {
		return platform.Insets{Top: 24, Bottom: 12}, true
	}
	w := &Window{}
	got := w.safeInsets(800, 600)
	if got.Top != 24 || got.Bottom != 12 {
		t.Fatalf("safeInsets = %+v, want top=24 bottom=12", got)
	}
}
