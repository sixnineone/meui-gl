//go:build android

package sdl3

// The on-screen keyboard inset, from our own Android code.
//
// SDL's safe area deliberately stops at the system bars, the gesture areas and the
// display cutout, so the IME is the one inset the seam has to ask for itself. It is
// read through the same JNI bridge as permissions and the system bars, and installed
// into contract.go's hook so platform.Window can report it without knowing which
// backend is underneath.

/*
#include "android_jni_helpers.h"

static int meui_android_keyboard_inset(void) {
	return meui_call_int("keyboardInset");
}
*/
import "C"

func init() { keyboardInsetFn = androidKeyboardInset }

// androidKeyboardInset reports the IME height in the window's pixels, or 0 when it is
// down, the platform is too old to say, or the call could not be made. A negative
// return is an ERROR from the JNI helper, and it must become 0 rather than a huge
// float32: the one way this can be wrong is by moving the shell's bar by garbage.
func androidKeyboardInset() float32 {
	code := int(C.meui_android_keyboard_inset())
	if code < 0 {
		return 0
	}
	return float32(code)
}
