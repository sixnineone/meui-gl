//go:build android

package sdl3

/*
#include "android_jni_helpers.h"

static int meui_android_haptic_supported(void) {
	return meui_call_bool("hapticSupported");
}

static int meui_android_haptic_play(int effect) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "hapticPlay", "(I)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)effect);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}
*/
import "C"

import (
	"fmt"

	"github.com/sixnineone/meui/platform"
)

type androidHaptics struct{}

func (androidHaptics) Supported() bool { return jniBool(callBool("hapticSupported")) }

func (androidHaptics) Play(h platform.Haptic) error {
	if !jniBool(int(C.meui_android_haptic_play(C.int(h)))) {
		return fmt.Errorf("haptics: Android refused the vibration")
	}
	return nil
}

func (a *App) Haptics() (platform.Haptics, bool) {
	h := androidHaptics{}
	if !h.Supported() {
		return nil, false
	}
	return h, true
}
