//go:build android

package sdl3

/*
#include <stdlib.h>
#include <string.h>

static int meui_sysprop(const char* name, char* buf, int bufsz) {
    // __system_property_get is in libc on Android; declared here to
    // avoid pulling <sys/system_properties.h> differences across API
    // levels (the symbol exists since API 1).
    extern int __system_property_get(const char*, char*);
    if (!name || !buf || bufsz <= 0) return 0;
    int n = __system_property_get(name, buf);
    if (n >= bufsz) n = bufsz - 1;
    buf[n] = 0;
    return n;
}
*/
import "C"
import (
	"os"
	"unsafe"
)

// envGet returns the MEUI_* flag value on Android: process environment
// first (am env / adb shell export), then the debug.* system property
// (adb shell setprop debug.meui.fps 0) — properties survive the
// zygote-launched app process where plain env vars do not.
func envGet(name string) string {
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	// Process environment (setenv via nativeSetenv where available,
	// or inherited). os.Getenv covers Go's own snapshot.
	// fallthrough to property below when unset.
	if v := os.Getenv(name); v != "" {
		return v
	}
	var buf [128]C.char
	propName := "debug.meui." + lowerKey(name)
	cprop := C.CString(propName)
	defer C.free(unsafe.Pointer(cprop))
	if C.meui_sysprop(cprop, (*C.char)(unsafe.Pointer(&buf[0])), 128) > 0 {
		return C.GoString(&buf[0])
	}
	return ""
}

func lowerKey(name string) string {
	b := []byte(name)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
