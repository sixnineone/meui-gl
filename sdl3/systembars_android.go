//go:build android

package sdl3

// System bars on Android, through JNI.
//
// Both calls are fire-and-forget: the Java side posts them to the main thread and the
// platform applies them asynchronously. So the return value means "the request was
// posted", not "it took effect" — reporting anything finer would be a lie, and an app
// that needs to know has the insets, which do change.

/*
#include "android_jni_helpers.h"

// meui_call_bool_str is the only helper that passes an argument, so both calls take
// their argument as a string. "1"/"0" for the boolean, and the appearance by name.
static int meui_android_set_edge_to_edge(const char* on) {
	return meui_call_bool_str("setEdgeToEdge", on);
}

static int meui_android_set_system_bar_appearance(const char* mode) {
	return meui_call_bool_str("setSystemBarAppearance", mode);
}
*/
import "C"

import (
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidSystemBars struct{}

func (androidSystemBars) SetEdgeToEdge(on bool) bool {
	v := "0"
	if on {
		v = "1"
	}
	cs := C.CString(v)
	defer C.free(unsafe.Pointer(cs))
	return jniBool(int(C.meui_android_set_edge_to_edge(cs)))
}

func (androidSystemBars) SetAppearance(a platform.BarAppearance) bool {
	// "auto" is passed through rather than resolved here: the Java side is where the
	// system's own preference is readable, and resolving it in Go would be a second source
	// of truth for the same question.
	cs := C.CString(a.String())
	defer C.free(unsafe.Pointer(cs))
	return jniBool(int(C.meui_android_set_system_bar_appearance(cs)))
}

func (a *App) SystemBars() (platform.SystemBars, bool) { return androidSystemBars{}, true }
