//go:build android

package window

/*
#include <stdlib.h>
#include <string.h>

static int meui_sysprop(const char* name, char* buf, int bufsz) {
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

func envGet(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	prop := "debug.meui."
	for _, c := range name {
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		prop += string(c)
	}
	cname := C.CString(prop)
	defer C.free(unsafe.Pointer(cname))
	var buf [128]C.char
	if C.meui_sysprop(cname, (*C.char)(unsafe.Pointer(&buf[0])), 128) > 0 {
		return C.GoString(&buf[0])
	}
	return ""
}
