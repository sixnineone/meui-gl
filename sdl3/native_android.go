//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
*/
import "C"

import (
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

// Native returns the Android escape hatch: the JNIEnv for the calling thread and
// the Activity, for the surfaces the seam deliberately does not abstract (BLE
// GATT, NFC, AR, manual camera controls).
//
// SDL owns the JVM attachment, so the Env is valid on this thread for as long as
// SDL says it is. The Activity is a LOCAL reference — an app that keeps it past
// the current frame must make a global reference itself.
func (a *App) Native() (platform.Native, bool) {
	env := unsafe.Pointer(C.meui_jni_env())
	activity := unsafe.Pointer(C.meui_android_activity())
	if env == nil || activity == nil {
		return nil, false
	}
	return platform.JNIHandle{Env: env, Activity: activity}, true
}
