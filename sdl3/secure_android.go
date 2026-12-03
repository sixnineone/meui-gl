//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>

static int meui_android_secure_set(const char* key, const void* data, int n) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "secureSet",
		"(Ljava/lang/String;[B)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring k = (*env)->NewStringUTF(env, key);
	jbyteArray a = (*env)->NewByteArray(env, (jsize)n);
	if (k == NULL || a == NULL) {
		if (k != NULL) (*env)->DeleteLocalRef(env, k);
		if (a != NULL) (*env)->DeleteLocalRef(env, a);
		meui_clear_exception(env);
		return MEUI_JNI_FAILED;
	}
	if (n > 0) (*env)->SetByteArrayRegion(env, a, 0, (jsize)n, (const jbyte*)data);
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, k, a);
	(*env)->DeleteLocalRef(env, k);
	(*env)->DeleteLocalRef(env, a);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}

static int meui_android_secure_get(const char* key, void** out, int* n) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "secureGet",
		"(Ljava/lang/String;)[B");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring k = (*env)->NewStringUTF(env, key);
	if (k == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jbyteArray a = (jbyteArray)(*env)->CallStaticObjectMethod(env, cls, mid, k);
	(*env)->DeleteLocalRef(env, k);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	if (a == NULL) return 0;
	*n = (int)(*env)->GetArrayLength(env, a);
	*out = malloc((size_t)*n);
	if (*out == NULL && *n > 0) {
		(*env)->DeleteLocalRef(env, a);
		return MEUI_JNI_FAILED;
	}
	if (*n > 0) (*env)->GetByteArrayRegion(env, a, 0, *n, (jbyte*)*out);
	(*env)->DeleteLocalRef(env, a);
	if (meui_clear_exception(env)) { free(*out); *out = NULL; return MEUI_JNI_FAILED; }
	return 1;
}

static int meui_android_secure_delete(const char* key) {
	return meui_call_bool_str("secureDelete", key);
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidSecureStorage struct{}

func (androidSecureStorage) Get(key string) ([]byte, error) {
	if key == "" {
		return nil, fmt.Errorf("secure: empty key")
	}
	ck := C.CString(key)
	defer C.free(unsafe.Pointer(ck))
	var p unsafe.Pointer
	var n C.int
	switch int(C.meui_android_secure_get(ck, &p, &n)) {
	case 1:
		defer C.free(p)
		if n == 0 {
			return []byte{}, nil
		}
		return C.GoBytes(p, n), nil
	case 0:
		return nil, platform.ErrSecureNotFound
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return nil, fmt.Errorf("secure: no Android activity yet")
	default:
		return nil, fmt.Errorf("secure: Android Keystore read failed")
	}
}

func (androidSecureStorage) Set(key string, value []byte) error {
	if key == "" {
		return fmt.Errorf("secure: empty key")
	}
	ck := C.CString(key)
	defer C.free(unsafe.Pointer(ck))
	var ptr unsafe.Pointer
	if len(value) > 0 {
		ptr = unsafe.Pointer(&value[0])
	}
	switch int(C.meui_android_secure_set(ck, ptr, C.int(len(value)))) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("secure: no Android activity yet")
	default:
		return fmt.Errorf("secure: Android Keystore write failed")
	}
}

func (androidSecureStorage) Delete(key string) error {
	if key == "" {
		return fmt.Errorf("secure: empty key")
	}
	ck := C.CString(key)
	defer C.free(unsafe.Pointer(ck))
	switch int(C.meui_android_secure_delete(ck)) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("secure: no Android activity yet")
	default:
		return fmt.Errorf("secure: Android Keystore delete failed")
	}
}

func (a *App) SecureStorage() (platform.SecureStorage, bool) { return androidSecureStorage{}, true }
