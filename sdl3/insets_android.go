//go:build android

package sdl3

// System-bar and display-cutout insets from our own Android code.
//
// SDL's safe area includes the side system-gesture regions. Using it as content
// margins letterboxed a 1080px phone by 78px on each side and by 275px at the
// top. The platform's system-bar + cutout insets are the actual occlusions;
// edge-back gestures are allowed to overlap content.

/*
#include "android_jni_helpers.h"

static int meui_android_safe_left(void)   { return meui_call_int("safeInsetLeft"); }
static int meui_android_safe_top(void)    { return meui_call_int("safeInsetTop"); }
static int meui_android_safe_right(void)  { return meui_call_int("safeInsetRight"); }
static int meui_android_safe_bottom(void) { return meui_call_int("safeInsetBottom"); }
*/
import "C"

import "github.com/sixnineone/meui/platform"

func init() { safeInsetsFn = androidSafeInsets }

func androidSafeInsets() (platform.Insets, bool) {
	l := int(C.meui_android_safe_left())
	t := int(C.meui_android_safe_top())
	r := int(C.meui_android_safe_right())
	b := int(C.meui_android_safe_bottom())
	if l < 0 || t < 0 || r < 0 || b < 0 {
		return platform.Insets{}, false
	}
	return platform.Insets{Left: float32(l), Top: float32(t), Right: float32(r), Bottom: float32(b)}, true
}
