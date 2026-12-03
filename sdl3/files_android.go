//go:build android

package sdl3

// Android file I/O behind platform.FileIO.
//
// SDL's document picker returns content:// URIs. The default platform FileIO
// only understands paths, so without this file a picked document "succeeds" at
// selection and fails at read. The ContentResolver in MeuiActivity reads and
// writes the stream; app-private files stay ordinary paths.

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static int meui_android_read_uri(const char* uri, void** out, int* n) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "readUri", "(Ljava/lang/String;)[B");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring u = (*env)->NewStringUTF(env, uri);
	if (u == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jbyteArray a = (jbyteArray)(*env)->CallStaticObjectMethod(env, cls, mid, u);
	(*env)->DeleteLocalRef(env, u);
	if ((*env)->ExceptionCheck(env)) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	if (a == NULL) return 0;
	*n = (int)(*env)->GetArrayLength(env, a);
	*out = malloc((size_t)*n);
	if (*out == NULL && *n > 0) {
		(*env)->DeleteLocalRef(env, a);
		return MEUI_JNI_FAILED;
	}
	if (*n > 0) (*env)->GetByteArrayRegion(env, a, 0, *n, (jbyte*)*out);
	(*env)->DeleteLocalRef(env, a);
	if ((*env)->ExceptionCheck(env)) { meui_clear_exception(env); free(*out); *out = NULL; return MEUI_JNI_FAILED; }
	return 1;
}

static int meui_android_write_uri(const char* uri, const void* data, int n) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "writeUri", "(Ljava/lang/String;[B)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring u = (*env)->NewStringUTF(env, uri);
	jbyteArray a = (*env)->NewByteArray(env, (jsize)n);
	if (u == NULL || a == NULL) {
		if (u != NULL) (*env)->DeleteLocalRef(env, u);
		if (a != NULL) (*env)->DeleteLocalRef(env, a);
		meui_clear_exception(env);
		return MEUI_JNI_FAILED;
	}
	if (n > 0) (*env)->SetByteArrayRegion(env, a, 0, (jsize)n, (const jbyte*)data);
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, u, a);
	(*env)->DeleteLocalRef(env, u);
	(*env)->DeleteLocalRef(env, a);
	if ((*env)->ExceptionCheck(env)) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	return ok ? 1 : 0;
}

static int meui_android_persist_uri(const char* uri) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "persistUri", "(Ljava/lang/String;)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring u = (*env)->NewStringUTF(env, uri);
	if (u == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, u);
	(*env)->DeleteLocalRef(env, u);
	if ((*env)->ExceptionCheck(env)) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	return ok ? 1 : 0;
}

static char* meui_android_files_dir(void) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return NULL;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return NULL;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "filesDir", "()Ljava/lang/String;");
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
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

func init() {
	platform.SetFileIO(platform.FileIO{
		Read:       androidReadFile,
		Write:      androidWriteFile,
		WriteQuick: androidWriteFile,
		Persist:    androidPersistFile,
	})
	platform.SetAppDataDir(androidAppDataDir)
}

func androidReadFile(ref platform.FileRef) ([]byte, error) {
	if ref.Scheme() == "path" {
		return os.ReadFile(ref.DisplayPath())
	}
	uri := ref.URI()
	if uri == "" {
		return nil, platform.ErrUnsupportedRef
	}
	cu := C.CString(uri)
	defer C.free(unsafe.Pointer(cu))
	var p unsafe.Pointer
	var n C.int
	code := int(C.meui_android_read_uri(cu, &p, &n))
	if code < 0 {
		return nil, fmt.Errorf("platform: Android file read failed (JNI %d)", code)
	}
	if code == 0 {
		return nil, errors.New("platform: Android could not open that document")
	}
	defer C.free(p)
	if n == 0 {
		return []byte{}, nil
	}
	return C.GoBytes(p, n), nil
}

func androidWriteFile(ref platform.FileRef, write func(io.Writer) error) error {
	if ref.Scheme() == "path" {
		path := ref.DisplayPath()
		if path == "" {
			return platform.ErrUnsupportedRef
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		if err := write(f); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	uri := ref.URI()
	if uri == "" {
		return platform.ErrUnsupportedRef
	}
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	cu := C.CString(uri)
	defer C.free(unsafe.Pointer(cu))
	data := buf.Bytes()
	var ptr unsafe.Pointer
	if len(data) > 0 {
		ptr = unsafe.Pointer(&data[0])
	}
	switch int(C.meui_android_write_uri(cu, ptr, C.int(len(data)))) {
	case 1:
		return nil
	case 0:
		return errors.New("platform: Android could not write that document")
	default:
		return errors.New("platform: Android file write failed")
	}
}

func androidPersistFile(ref platform.FileRef) error {
	if ref.Scheme() == "path" {
		return nil
	}
	uri := ref.URI()
	if uri == "" {
		return platform.ErrUnsupportedRef
	}
	cu := C.CString(uri)
	defer C.free(unsafe.Pointer(cu))
	switch int(C.meui_android_persist_uri(cu)) {
	case 1:
		return nil
	case 0:
		return errors.New("platform: Android did not grant a persistable URI")
	default:
		return errors.New("platform: Android could not persist that URI")
	}
}

func androidAppDataDir(app string) (platform.FileRef, error) {
	dir := C.meui_android_files_dir()
	if dir == nil {
		return platform.FileRef{}, errors.New("platform: Android files directory is unavailable")
	}
	path := C.GoString(dir)
	C.free(unsafe.Pointer(dir))
	if path == "" {
		return platform.FileRef{}, errors.New("platform: Android files directory is empty")
	}
	if app != "" {
		path += "/" + app
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return platform.FileRef{}, err
	}
	return platform.PathRef(path), nil
}
