//go:build android

package sdl3

// Display density from the Android activity. The window is a physical-pixel
// surface; the toolkit's coordinates and fonts are logical, so every draw,
// input point and inset crosses this scale exactly once.

/*
#include "android_jni_helpers.h"

static int meui_android_density_milli(void) {
	return meui_call_int("densityMilli");
}
*/
import "C"

func init() {
	windowScaleFn = androidScale
	// Window.Scale() is the density; the toolkit does not need a second
	// theme-font scale on top of the canvas transform.
	contentScaleFn = func(uint32) float32 { return 1 }
}

func androidScale() float32 {
	v := int(C.meui_android_density_milli())
	if v <= 0 {
		return 1
	}
	return float32(v) / 1000
}
