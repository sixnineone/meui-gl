//go:build android

package sdl3

/*
#include "android_jni_helpers.h"

static int meui_android_accessibility_enabled(void) {
	return meui_call_bool("accessibilityEnabled");
}

static int meui_android_announce(const char* message) {
	return meui_call_bool_str("announce", message);
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidAccessibility struct{}

func (androidAccessibility) Enabled() bool { return jniBool(callBool("accessibilityEnabled")) }

func (androidAccessibility) Announce(message string) error {
	cs := C.CString(message)
	defer C.free(unsafe.Pointer(cs))
	if !jniBool(int(C.meui_android_announce(cs))) {
		return fmt.Errorf("accessibility: Android could not announce the message")
	}
	return nil
}

func (a *App) Accessibility() (platform.Accessibility, bool) { return androidAccessibility{}, true }
