//go:build android

package sdl3

// Location and biometrics on Android.
//
// Location is two queries. Biometrics is a query plus a PROMPT, so it reuses the
// permission bridge's shape: ask, then wait on a channel for a callback that
// arrives on the Android main thread — a different goroutine — rather than
// pumping, because nothing about it travels through the SDL queue.

/*
#include "android_jni_helpers.h"

// meui_last_location copies the platform's {lat, lon, accuracy, ageMillis} into
// out. Returns 1 when it wrote one, 0 when there is no fix, negative on error.
static int meui_last_location(double* out) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "lastLocation", "()[D");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jdoubleArray arr = (jdoubleArray)(*env)->CallStaticObjectMethod(env, cls, mid);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	if (arr == NULL) return 0;
	if ((*env)->GetArrayLength(env, arr) < 4) { (*env)->DeleteLocalRef(env, arr); return 0; }
	(*env)->GetDoubleArrayRegion(env, arr, 0, 4, out);
	(*env)->DeleteLocalRef(env, arr);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return 1;
}

static int meui_start_location(long min_time_ms, float min_distance) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "startLocation", "(JF)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid,
		(jlong)min_time_ms, (jfloat)min_distance);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}

static int meui_start_background_location(long interval_ms, float distance) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "startBackgroundLocation", "(JF)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid,
		(jlong)interval_ms, (jfloat)distance);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}

static int meui_stop_location(void) {
	return meui_call_bool("stopLocation");
}

static int meui_biometric_authenticate(const char* reason) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "biometricAuthenticate",
		"(Ljava/lang/String;)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jstring r = (*env)->NewStringUTF(env, reason);
	if (r == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean ok = (*env)->CallStaticBooleanMethod(env, cls, mid, r);
	(*env)->DeleteLocalRef(env, r);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return ok ? 1 : 0;
}
*/
import "C"

import (
	"fmt"
	"log"
	"sync"
	"time"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

// --- location -------------------------------------------------------------

type androidLocation struct{}

var (
	locationMu   sync.Mutex
	locationFn   func(platform.Position)
	locationOn   bool
	locationLast platform.Position
	locationHave bool
)

func (androidLocation) Enabled() bool {
	return jniBool(callBool("locationEnabled"))
}

func (androidLocation) Start(opts platform.LocationOptions, fn func(platform.Position)) (func(), error) {
	if fn == nil {
		return nil, fmt.Errorf("location: nil callback")
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = time.Second
	}
	locationMu.Lock()
	if locationOn {
		locationMu.Unlock()
		return nil, fmt.Errorf("location: updates are already started")
	}
	locationFn = fn
	locationOn = true
	locationMu.Unlock()
	var ok bool
	if opts.Background {
		ok = jniBool(int(C.meui_start_background_location(C.long(interval.Milliseconds()), C.float(opts.MinDistance))))
	} else {
		ok = jniBool(int(C.meui_start_location(C.long(interval.Milliseconds()), C.float(opts.MinDistance))))
	}
	if !ok {
		locationMu.Lock()
		locationOn = false
		locationFn = nil
		locationMu.Unlock()
		return nil, fmt.Errorf("location: Android could not start updates (permission or foreground-service declaration?)")
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			C.meui_stop_location()
			locationMu.Lock()
			locationOn = false
			locationFn = nil
			locationMu.Unlock()
		})
	}, nil
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeLocation
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeLocation(env *C.JNIEnv, clazz C.jclass, lat C.jdouble, lon C.jdouble, accuracy C.jdouble, when C.jlong) {
	pos := platform.Position{
		Latitude:       float64(lat),
		Longitude:      float64(lon),
		AccuracyMeters: float64(accuracy),
		At:             time.UnixMilli(int64(when)),
	}
	platform.InvokeTask(func() {
		locationMu.Lock()
		if locationHave && locationLast.At.Equal(pos.At) &&
			locationLast.Latitude == pos.Latitude && locationLast.Longitude == pos.Longitude {
			locationMu.Unlock()
			return
		}
		locationLast, locationHave = pos, true
		fn := locationFn
		locationMu.Unlock()
		if fn != nil {
			fn(pos)
		}
	})
}

func (androidLocation) Last() (platform.Position, bool) {
	var out [4]C.double
	switch int(C.meui_last_location(&out[0])) {
	case 1:
		return platform.Position{
			Latitude:       float64(out[0]),
			Longitude:      float64(out[1]),
			AccuracyMeters: float64(out[2]),
			At:             time.Now().Add(-time.Duration(float64(out[3])) * time.Millisecond),
		}, true
	default:
		// 0 is "no fix", negative is an error; both mean the same to an app, and
		// neither is worth a log line on a device that simply has no fix yet.
		return platform.Position{}, false
	}
}

// --- biometrics -----------------------------------------------------------

// biometricResult carries one answer from the JNI callback to Authenticate.
// Buffered, so the callback never blocks on an Authenticate that gave up.
var biometricResult = make(chan bool, 1)

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeBiometricResult
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeBiometricResult(env *C.JNIEnv, clazz C.jclass, ok C.jboolean) {
	select {
	case biometricResult <- ok == C.JNI_TRUE:
	default:
	}
}

type androidBiometrics struct{}

func (androidBiometrics) Available() bool {
	return jniBool(callBool("biometricAvailable"))
}

func (b androidBiometrics) Authenticate(reason string) bool {
	if !b.Available() {
		return false
	}
	// Drain a stale answer so the reply we read is ours.
	select {
	case <-biometricResult:
	default:
	}

	c := C.CString(reason)
	posted := int(C.meui_biometric_authenticate(c))
	C.free(unsafe.Pointer(c))
	if posted != 1 {
		log.Printf("[sdl3] biometric prompt not shown (code %d)", posted)
		return false
	}

	select {
	case ok := <-biometricResult:
		return ok
	case <-biometricTimeout():
		// The prompt was dismissed by the system, or the activity went away.
		return false
	}
}

// biometricTimeout bounds the wait for the prompt. A variable so a test can
// shorten it.
var biometricTimeout = func() <-chan time.Time {
	return time.After(2 * time.Minute)
}

// --- accessors ------------------------------------------------------------

func (a *App) Location() (platform.Location, bool)     { return androidLocation{}, true }
func (a *App) Biometrics() (platform.Biometrics, bool) { return androidBiometrics{}, true }
