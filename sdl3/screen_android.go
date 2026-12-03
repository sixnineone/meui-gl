//go:build android

package sdl3

/*
#include "android_jni_helpers.h"

static int meui_android_keep_awake(const char* on) {
	return meui_call_bool_str("setKeepAwake", on);
}

static int meui_android_orientation_lock(const char* mode) {
	return meui_call_bool_str("setOrientationLock", mode);
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidScreen struct{}

func (androidScreen) SetKeepAwake(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	cs := C.CString(v)
	defer C.free(unsafe.Pointer(cs))
	switch int(C.meui_android_keep_awake(cs)) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("screen: no Android activity yet")
	default:
		return fmt.Errorf("screen: Android refused the keep-awake request")
	}
}

func (androidScreen) SetOrientationLock(lock platform.OrientationLock) error {
	cs := C.CString(lock.String())
	defer C.free(unsafe.Pointer(cs))
	switch int(C.meui_android_orientation_lock(cs)) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("screen: no Android activity yet")
	default:
		return fmt.Errorf("screen: Android refused the orientation request")
	}
}

func (a *App) Screen() (platform.Screen, bool) { return androidScreen{}, true }
