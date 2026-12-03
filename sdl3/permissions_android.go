//go:build android

package sdl3

// Permissions on Android, through JNI.
//
// Android is the platform where this bridge is unavoidable: there is no NDK
// permission API, and the NDK's own answer is that most app-facing APIs are
// Java-only. The seam hides it — an app asks for platform.PermissionCamera and
// never sees a JNIEnv.
//
// The shape of the call, and why:
//
//   - The Java class is MeuiActivity (our SDLActivity subclass). FindClass from
//     a native thread cannot see application classes, so the class is taken from
//     the ACTIVITY OBJECT instead — GetObjectClass on SDL_GetAndroidActivity's
//     result — which is loaded by the right class loader.
//   - requestPermissions belongs on the Android MAIN thread, while our UI thread
//     is SDL's own pthread, so the Java side posts it with runOnUiThread.
//   - The answer arrives on the main thread, i.e. a DIFFERENT goroutine, which
//     is why Request waits on a channel rather than pumping: there is nothing in
//     the SDL queue to pump for this, and blocking cannot deadlock the thread
//     that delivers it.

/*
#include "android_jni_helpers.h"

// 0 granted, -1 denied, -2 no activity, -3 any JNI failure.
static int meui_android_permission_status(const char* permission) {
	return meui_call_int_str("permissionStatus", permission);
}

// 1 posted, 0 not posted, and a NEGATIVE code when the call could not be made at
// all: -2 no activity, -3 any JNI failure. (It was 0 = posted until the P7.2
// refactor moved this onto the shared meui_call_bool_str, whose convention is
// 1 = true; the Go check below kept the old convention and read every successful
// post as a failure, which is why Request returned "unknown" and never waited.)
static int meui_android_permission_request(const char* permission) {
	return meui_call_bool_str("requestPermission", permission);
}

static int meui_android_permission_state(const char* permission) {
	return meui_call_int_str("permissionState", permission);
}

static int meui_android_should_explain(const char* permission) {
	return meui_call_bool_str("shouldExplainPermission", permission);
}

static int meui_android_sdk_int(void) {
	return meui_call_int("sdkInt");
}

// The first grant result, or -3 when the array is empty.
static int meui_grant_result(JNIEnv* env, jintArray grantResults) {
	if (env == NULL || grantResults == NULL) return -3;
	if ((*env)->GetArrayLength(env, grantResults) < 1) return -3;
	jint v = -1;
	(*env)->GetIntArrayRegion(env, grantResults, 0, 1, &v);
	return (int)v;
}
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

// permissionTimeout bounds the wait for the OS to answer. It is a variable so a
// test can shorten it.
var permissionTimeout = func() <-chan time.Time {
	return time.After(2 * time.Minute)
}

// permissionAndroidNames is the base mapping. Some names depend on API level
// (notification permission, media/storage, Bluetooth), so the resolver below
// applies the platform's fallbacks rather than pretending API 33 names exist
// on API 26.
var permissionAndroidNames = map[platform.Permission]string{
	platform.PermissionCamera:             "android.permission.CAMERA",
	platform.PermissionMicrophone:         "android.permission.RECORD_AUDIO",
	platform.PermissionLocation:           "android.permission.ACCESS_FINE_LOCATION",
	platform.PermissionLocationBackground: "android.permission.ACCESS_BACKGROUND_LOCATION",
	platform.PermissionNotifications:      "android.permission.POST_NOTIFICATIONS",
	platform.PermissionBluetooth:          "android.permission.BLUETOOTH_CONNECT",
	platform.PermissionBluetoothScan:      "android.permission.BLUETOOTH_SCAN",
	platform.PermissionContacts:           "android.permission.READ_CONTACTS",
	platform.PermissionCalendar:           "android.permission.READ_CALENDAR",
	platform.PermissionPhotos:             "android.permission.READ_MEDIA_IMAGES",
	platform.PermissionVibrate:            "android.permission.VIBRATE",
	platform.PermissionMotion:             "android.permission.ACTIVITY_RECOGNITION",
	platform.PermissionStorageRead:        "android.permission.READ_EXTERNAL_STORAGE",
}

var androidSDKMu sync.Mutex
var androidSDK int

func androidSDKLevel() int {
	androidSDKMu.Lock()
	defer androidSDKMu.Unlock()
	if androidSDK > 0 {
		return androidSDK
	}
	n := int(C.meui_android_sdk_int())
	if n > 0 {
		androidSDK = n
	}
	return n
}

// permissionAndroidName resolves the neutral permission for this API level.
func permissionAndroidName(p platform.Permission) (string, bool) {
	api := androidSDKLevel()
	switch p {
	case platform.PermissionNotifications:
		if api >= 33 {
			return permissionAndroidNames[p], true
		}
		return "", false // handled by notificationsSupported/areNotificationsEnabled
	case platform.PermissionLocationBackground:
		if api < 29 {
			return "", false
		}
	case platform.PermissionBluetooth:
		if api < 31 {
			return "android.permission.BLUETOOTH", true
		}
	case platform.PermissionBluetoothScan:
		if api < 31 {
			return "android.permission.BLUETOOTH_ADMIN", true
		}
	case platform.PermissionPhotos:
		if api < 33 {
			return "android.permission.READ_EXTERNAL_STORAGE", true
		}
	case platform.PermissionStorageRead:
		if api >= 33 {
			return "", false
		}
		return "android.permission.READ_EXTERNAL_STORAGE", true
	case platform.PermissionMotion:
		if api < 29 {
			return "", false
		}
	}
	n, ok := permissionAndroidNames[p]
	return n, ok
}

func installTimePermission(p platform.Permission) bool {
	switch p {
	case platform.PermissionVibrate:
		return true
	case platform.PermissionBluetooth, platform.PermissionBluetoothScan:
		return androidSDKLevel() < 31
	}
	return false
}

// permissionResult carries one answer from the JNI callback to Request. Buffered,
// so the callback never blocks on a Request that has already given up.
var permissionResult = make(chan platform.PermissionStatus, 1)

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativePermissionResult
func Java_dev_flipmode_meui_platform_MeuiActivity_nativePermissionResult(env *C.JNIEnv, clazz C.jclass, requestCode C.jint, grantResults C.jintArray) {
	// The callback runs on the Android MAIN thread, which is a different
	// goroutine from the one waiting in Request. That is fine — a channel is
	// exactly the tool — and it is why Request does not need to pump.
	status := platform.PermissionDenied
	switch int(C.meui_grant_result(env, grantResults)) {
	case 0:
		status = platform.PermissionGranted
	case -1:
		status = platform.PermissionDenied
	default:
		status = platform.PermissionUnknown
	}
	select {
	case permissionResult <- status:
	default: // a stale answer nobody is waiting for
	}
}

type androidPermissions struct {
	mu      sync.Mutex
	waiting bool
}

func androidPermissionName(p platform.Permission) (string, bool) {
	return permissionAndroidName(p)
}

func (a *androidPermissions) Known() []platform.Permission {
	out := make([]platform.Permission, 0, len(permissionAndroidNames))
	for p := range permissionAndroidNames {
		if _, ok := permissionAndroidName(p); ok {
			out = append(out, p)
		} else if p == platform.PermissionNotifications && androidSDKLevel() < 33 {
			out = append(out, p)
		}
	}
	return out
}

func (a *androidPermissions) Status(p platform.Permission) platform.PermissionStatus {
	name, ok := androidPermissionName(p)
	if !ok {
		if p == platform.PermissionNotifications && androidSDKLevel() < 33 {
			if jniBool(callBool("notificationsSupported")) {
				return platform.PermissionGranted
			}
			return platform.PermissionRestricted
		}
		return platform.PermissionUnavailable
	}
	if installTimePermission(p) {
		cname := C.CString(name)
		defer C.free(unsafe.Pointer(cname))
		switch int(C.meui_android_permission_status(cname)) {
		case 0:
			return platform.PermissionGranted
		case -2:
			return platform.PermissionUnknown
		default:
			return platform.PermissionDenied
		}
	}
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	switch int(C.meui_android_permission_state(cname)) {
	case 0:
		return platform.PermissionGranted
	case 1:
		return platform.PermissionNotDetermined
	case 2:
		return platform.PermissionDenied
	case 3:
		return platform.PermissionRestricted
	case -2:
		return platform.PermissionUnknown
	default:
		return platform.PermissionUnknown
	}
}

// ShouldExplain reports Android's own rationale recommendation. It is false
// before the first ask and after "don't ask again", which is exactly the
// distinction the coarse status cannot carry.
func (a *androidPermissions) ShouldExplain(p platform.Permission) bool {
	name, ok := permissionAndroidName(p)
	if !ok || installTimePermission(p) {
		return false
	}
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	return jniBool(int(C.meui_android_should_explain(cname)))
}

func (a *androidPermissions) Request(p platform.Permission) platform.PermissionStatus {
	name, ok := androidPermissionName(p)
	if !ok {
		return platform.PermissionUnavailable
	}
	// Already granted: asking again would be a no-op dialog.
	if st := a.Status(p); st == platform.PermissionGranted {
		return st
	}

	a.mu.Lock()
	if a.waiting {
		a.mu.Unlock()
		return platform.PermissionUnknown // one at a time; the OS shows one dialog
	}
	a.waiting = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.waiting = false
		a.mu.Unlock()
	}()

	// Drain a stale answer before asking, so the reply we read is ours.
	select {
	case <-permissionResult:
	default:
	}

	cname := C.CString(name)
	posted := int(C.meui_android_permission_request(cname))
	C.free(unsafe.Pointer(cname))
	// jniBool, not `posted != 0`: the helper returns 1 for a successful post. The
	// old check was written against the pre-P7.2 inline helper (0 = posted), so it
	// treated every post as a failure and returned Unknown WITHOUT waiting — the
	// dialog appeared, the user answered, and the answer was discarded.
	if !jniBool(posted) {
		return platform.PermissionUnknown
	}

	select {
	case <-permissionResult:
		return a.Status(p)
	case <-permissionTimeout():
		// No answer: the dialog was dismissed, or the activity went away.
		return a.Status(p)
	}
}

var androidPermissionsInstance = &androidPermissions{}

func (a *App) Permissions() (platform.Permissions, bool) {
	return androidPermissionsInstance, true
}
