//go:build android

package sdl3

// Connectivity, sharing and notifications on Android.
//
// All three are thin: the platform SDK does the work and the seam only hides
// which SDK it was. They share the JNI plumbing in android_jni_helpers.h with
// the permission bridge, which is where the interesting parts (the activity's
// class loader, the main-thread rule, the callback) are explained.

/*
#include "android_jni_helpers.h"

static int meui_share_text(const char* text, const char* url) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "shareText",
		"(Ljava/lang/String;Ljava/lang/String;)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring t = (*env)->NewStringUTF(env, text);
	jstring u = (*env)->NewStringUTF(env, url);
	if (t == NULL || u == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, t, u);
	(*env)->DeleteLocalRef(env, t);
	(*env)->DeleteLocalRef(env, u);
	if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	return r ? 1 : 0;
}

static int meui_notify(const char* title, const char* body, int id) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "notify",
		"(Ljava/lang/String;Ljava/lang/String;I)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring t = (*env)->NewStringUTF(env, title);
	jstring b = (*env)->NewStringUTF(env, body);
	if (t == NULL || b == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, t, b, (jint)id);
	(*env)->DeleteLocalRef(env, t);
	(*env)->DeleteLocalRef(env, b);
	if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	return r ? 1 : 0;
}
*/
import "C"

import (
	"fmt"
	"log"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

// callBool calls a static no-argument boolean method on the activity.
//
// It LOGS a negative result, because the seam's (bool, bool) shape cannot carry
// an error: without this, "the JNI call failed" and "the answer is no" are the
// same value, and a wrong method signature would look like a device with no
// network forever.
func callBool(name string) int {
	p := C.CString(name)
	defer C.free(unsafe.Pointer(p))
	r := int(C.meui_call_bool(p))
	if r < 0 {
		log.Printf("[sdl3] JNI %s failed (code %d): -2 no activity, -3 call failed", name, r)
	}
	return r
}

// --- connectivity ---------------------------------------------------------

type androidConnectivity struct{}

// Online reads the active network's capabilities. Both answers come from the
// same connection manager, so they are consistent with each other.
func (androidConnectivity) Online() (bool, bool) {
	return jniBool(callBool("networkOnline")), jniBool(callBool("networkMetered"))
}

// --- sharing --------------------------------------------------------------

type androidShare struct{}

func (androidShare) Text(text, url string) error {
	ct := C.CString(text)
	cu := C.CString(url)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cu))
	switch int(C.meui_share_text(ct, cu)) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("share: no Android activity yet")
	default:
		return fmt.Errorf("share: the platform refused to open a chooser")
	}
}

// --- notifications --------------------------------------------------------

type androidNotifications struct{}

func (androidNotifications) Supported() bool {
	return jniBool(callBool("notificationsSupported"))
}

func (androidNotifications) Post(n platform.Notification) error {
	ct := C.CString(n.Title)
	cb := C.CString(n.Body)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cb))
	switch int(C.meui_notify(ct, cb, C.int(n.ID))) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("notifications: no Android activity yet")
	default:
		// The usual cause is POST_NOTIFICATIONS not being granted, or the user
		// switching the app's notifications off. Reporting it is the seam's job;
		// prompting for it is the app's.
		return fmt.Errorf("notifications: not shown — permission missing or notifications are off")
	}
}

// --- accessors ------------------------------------------------------------

func (a *App) Connectivity() (platform.Connectivity, bool) { return androidConnectivity{}, true }
func (a *App) Share() (platform.Share, bool)               { return androidShare{}, true }
func (a *App) Notifications() (platform.Notifications, bool) {
	return androidNotifications{}, true
}
