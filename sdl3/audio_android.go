//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static int meui_android_audio_play(const void* data, int n, int rate, int channels) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "audioPlay", "([BII)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jbyteArray a = (*env)->NewByteArray(env, (jsize)n);
	if (a == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	if (n > 0) (*env)->SetByteArrayRegion(env, a, 0, (jsize)n, (const jbyte*)data);
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, a, (jint)rate, (jint)channels);
	(*env)->DeleteLocalRef(env, a);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}

static int meui_android_audio_record_start(int rate, int channels) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "audioRecordStart", "(II)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)rate, (jint)channels);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}

static int meui_android_audio_record_stop(void) {
	return meui_call_bool("audioRecordStop");
}

static void meui_android_audio_stop_playback(void) {
	meui_call_bool("audioStopPlayback");
}

static int meui_jbytearray_copy(JNIEnv* env, jbyteArray a, void** out, int* n) {
	if (env == NULL || a == NULL) return 0;
	*n = (int)(*env)->GetArrayLength(env, a);
	*out = malloc((size_t)*n);
	if (*out == NULL && *n > 0) return 0;
	if (*n > 0) (*env)->GetByteArrayRegion(env, a, 0, *n, (jbyte*)*out);
	if (meui_clear_exception(env)) { free(*out); *out = NULL; return 0; }
	return 1;
}
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidAudio struct{}

var (
	audioMu      sync.Mutex
	audioRecord  func([]byte)
	audioStarted bool
)

func (androidAudio) PlayPCM(rate, channels int, data []byte) (func(), error) {
	if rate <= 0 || len(data) == 0 {
		return nil, fmt.Errorf("audio: need a positive rate and PCM data")
	}
	if channels != 1 && channels != 2 {
		return nil, fmt.Errorf("audio: channels must be 1 or 2")
	}
	var p unsafe.Pointer
	if len(data) > 0 {
		p = unsafe.Pointer(&data[0])
	}
	if !jniBool(int(C.meui_android_audio_play(p, C.int(len(data)), C.int(rate), C.int(channels)))) {
		return nil, fmt.Errorf("audio: Android could not start playback")
	}
	var once sync.Once
	return func() {
		once.Do(func() { C.meui_android_audio_stop_playback() })
	}, nil
}

func (androidAudio) RecordPCM(rate, channels int, fn func([]byte)) (func(), error) {
	if rate <= 0 || fn == nil {
		return nil, fmt.Errorf("audio: need a positive rate and a callback")
	}
	if channels != 1 && channels != 2 {
		return nil, fmt.Errorf("audio: channels must be 1 or 2")
	}
	audioMu.Lock()
	if audioStarted {
		audioMu.Unlock()
		return nil, fmt.Errorf("audio: recording is already started")
	}
	audioRecord = fn
	audioStarted = true
	audioMu.Unlock()
	if !jniBool(int(C.meui_android_audio_record_start(C.int(rate), C.int(channels)))) {
		audioMu.Lock()
		audioStarted = false
		audioRecord = nil
		audioMu.Unlock()
		return nil, fmt.Errorf("audio: Android could not start recording (microphone permission?)")
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			C.meui_android_audio_record_stop()
			audioMu.Lock()
			audioStarted = false
			audioRecord = nil
			audioMu.Unlock()
		})
	}, nil
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeAudioData
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeAudioData(env *C.JNIEnv, clazz C.jclass, a C.jbyteArray) {
	if a == 0 {
		return
	}
	var p unsafe.Pointer
	var n C.int
	if C.meui_jbytearray_copy(env, a, &p, &n) == 0 {
		return
	}
	if p != nil {
		defer C.free(p)
	}
	audioMu.Lock()
	fn := audioRecord
	audioMu.Unlock()
	if fn == nil {
		return
	}
	// The audio thread is the documented exception: deliver directly and let
	// the app copy the chunk into its own queue if it needs UI-thread work.
	fn(C.GoBytes(p, n))
}

func (a *App) Audio() (platform.Audio, bool) { return androidAudio{}, true }
