//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static int meui_android_pick_image(void) {
	return meui_call_bool("pickImage");
}

static int meui_android_capture_image(void) {
	return meui_call_bool("captureImage");
}

static char* meui_jstring_dup2(JNIEnv* env, jstring s) {
	if (env == NULL || s == NULL) return NULL;
	const char* c = (*env)->GetStringUTFChars(env, s, NULL);
	if (c == NULL) return NULL;
	char* out = strdup(c);
	(*env)->ReleaseStringUTFChars(env, s, c);
	return out;
}
*/
import "C"

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

var (
	imageResult   = make(chan string, 1)
	captureResult = make(chan string, 1)
	imageMu       sync.Mutex
	imageBusy     bool
)

type androidMedia struct{}

func (androidMedia) PickImage() (platform.FileRef, error) {
	imageMu.Lock()
	if imageBusy {
		imageMu.Unlock()
		return platform.FileRef{}, fmt.Errorf("media: an image picker is already open")
	}
	imageBusy = true
	imageMu.Unlock()
	defer func() {
		imageMu.Lock()
		imageBusy = false
		imageMu.Unlock()
	}()

	select {
	case <-imageResult:
	default:
	}
	if !jniBool(callBool("pickImage")) {
		return platform.FileRef{}, fmt.Errorf("media: Android could not open the image picker")
	}
	select {
	case uri := <-imageResult:
		if uri == "" {
			return platform.FileRef{}, fmt.Errorf("media: image pick cancelled")
		}
		ref := platform.RefFor(uri)
		if err := platform.PersistFile(ref); err != nil {
			// A Photo Picker grant is intentionally process-scoped; a failure to
			// persist is not a failure to read now.
			_ = err
		}
		return ref, nil
	case <-time.After(5 * time.Minute):
		return platform.FileRef{}, fmt.Errorf("media: image picker timed out")
	}
}

func (androidMedia) CaptureImage() (platform.FileRef, error) {
	imageMu.Lock()
	if imageBusy {
		imageMu.Unlock()
		return platform.FileRef{}, fmt.Errorf("media: an image picker is already open")
	}
	imageBusy = true
	imageMu.Unlock()
	defer func() {
		imageMu.Lock()
		imageBusy = false
		imageMu.Unlock()
	}()

	select {
	case <-captureResult:
	default:
	}
	if !jniBool(callBool("captureImage")) {
		return platform.FileRef{}, fmt.Errorf("media: Android could not open the camera")
	}
	select {
	case uri := <-captureResult:
		if uri == "" {
			return platform.FileRef{}, fmt.Errorf("media: camera capture cancelled")
		}
		return platform.RefFor(uri), nil
	case <-time.After(5 * time.Minute):
		return platform.FileRef{}, fmt.Errorf("media: camera capture timed out")
	}
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeImageCaptured
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeImageCaptured(env *C.JNIEnv, clazz C.jclass, uri C.jstring) {
	s := ""
	if uri != 0 {
		p := C.meui_jstring_dup2(env, uri)
		if p != nil {
			s = C.GoString(p)
			C.free(unsafe.Pointer(p))
		}
	}
	select {
	case captureResult <- s:
	default:
	}
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeImagePicked
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeImagePicked(env *C.JNIEnv, clazz C.jclass, uri C.jstring) {
	s := ""
	if uri != 0 {
		p := C.meui_jstring_dup2(env, uri)
		if p != nil {
			s = C.GoString(p)
			C.free(unsafe.Pointer(p))
		}
	}
	select {
	case imageResult <- s:
	default:
	}
}

func (a *App) Media() (platform.Media, bool) { return androidMedia{}, true }
