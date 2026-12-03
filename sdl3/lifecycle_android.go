//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
*/
import "C"

import (
	"github.com/sixnineone/meui/platform"
)

// Java lifecycle callbacks. SDL's Android backend posts lifecycle events
// through its event subsystem, but the Activity callbacks are the ground truth
// and arrive even when the SDL event queue is not being pumped (which is the
// whole point of a background transition). The Java side calls these directly.
func androidLifecycle(state platform.LifecycleState) {
	switch state {
	case platform.LifecycleBackground:
		dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecyclePause}, state)
	case platform.LifecycleActive:
		dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleResume}, state)
	case platform.LifecycleTerminating:
		dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleDestroy}, state)
	}
}

func androidLowMemory() {
	dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleLowMemory}, appLifecycle.State())
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeLifecycleChanged
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeLifecycleChanged(env *C.JNIEnv, clazz C.jclass, state C.jint) {
	platform.InvokeTask(func() { androidLifecycle(platform.LifecycleState(state)) })
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeAppLowMemory
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeAppLowMemory(env *C.JNIEnv, clazz C.jclass) {
	platform.InvokeTask(androidLowMemory)
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeOrientationChanged
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeOrientationChanged(env *C.JNIEnv, clazz C.jclass, orientation C.jint) {
	o := platform.OrientationUnknown
	if orientation == 1 {
		o = platform.OrientationPortrait
	} else if orientation == 2 {
		o = platform.OrientationLandscape
	}
	platform.InvokeTask(func() { appOrientation.set(o) })
}
