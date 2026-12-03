//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static char* meui_android_device_info(void) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return NULL;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return NULL;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "deviceInfo", "()Ljava/lang/String;");
	if (mid == NULL) { meui_clear_exception(env); return NULL; }
	jstring s = (jstring)(*env)->CallStaticObjectMethod(env, cls, mid);
	if ((*env)->ExceptionCheck(env)) { meui_clear_exception(env); return NULL; }
	if (s == NULL) return NULL;
	const char* c = (*env)->GetStringUTFChars(env, s, NULL);
	if (c == NULL) { (*env)->DeleteLocalRef(env, s); return NULL; }
	char* out = strdup(c);
	(*env)->ReleaseStringUTFChars(env, s, c);
	(*env)->DeleteLocalRef(env, s);
	return out;
}
*/
import "C"

import (
	"strings"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

func deviceInfo() platform.DeviceInfo {
	p := C.meui_android_device_info()
	if p == nil {
		return platform.DeviceInfo{OSName: "android"}
	}
	defer C.free(unsafe.Pointer(p))
	parts := strings.SplitN(C.GoString(p), "\n", 7)
	for len(parts) < 7 {
		parts = append(parts, "")
	}
	return platform.DeviceInfo{
		Manufacturer: parts[0],
		Model:        parts[1],
		OSName:       "android",
		OSVersion:    parts[2],
		Locale:       parts[3],
		AppID:        parts[4],
		AppVersion:   parts[5],
	}
}
