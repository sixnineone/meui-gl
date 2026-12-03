//go:build android

package sdl3

/*
#include "android_jni_helpers.h"

static int meui_android_sensor_available(int kind) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "sensorAvailable", "(I)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)kind);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}

static int meui_android_sensor_start(int kind, int rate) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "startSensor", "(II)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)kind, (jint)rate);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}

static int meui_android_sensor_stop(int kind) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "stopSensor", "(I)Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)kind);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}
*/
import "C"

import (
	"fmt"
	"sync"
	"time"

	"github.com/sixnineone/meui/platform"
)

type androidSensors struct {
	mu   sync.Mutex
	subs map[platform.SensorKind]func(platform.SensorSample)
}

var androidSensorSet = &androidSensors{subs: map[platform.SensorKind]func(platform.SensorSample){}}

func sensorAndroidCode(k platform.SensorKind) (int, bool) {
	switch k {
	case platform.SensorAccelerometer:
		return 0, true
	case platform.SensorGyroscope:
		return 1, true
	case platform.SensorMagnetometer:
		return 2, true
	case platform.SensorStepCounter:
		return 3, true
	case platform.SensorBarometer:
		return 4, true
	default:
		return 0, false
	}
}

func (s *androidSensors) Has(k platform.SensorKind) bool {
	code, ok := sensorAndroidCode(k)
	if !ok {
		return false
	}
	return jniBool(int(C.meui_android_sensor_available(C.int(code))))
}

func (s *androidSensors) Start(k platform.SensorKind, fn func(platform.SensorSample)) (func(), error) {
	return s.StartWithRate(k, platform.SensorRateNormal, fn)
}

func (s *androidSensors) StartWithRate(k platform.SensorKind, rate platform.SensorRate, fn func(platform.SensorSample)) (func(), error) {
	code, ok := sensorAndroidCode(k)
	if !ok {
		return nil, fmt.Errorf("sensors: unsupported kind %v", k)
	}
	if fn == nil {
		return nil, fmt.Errorf("sensors: nil callback")
	}
	s.mu.Lock()
	if _, exists := s.subs[k]; exists {
		s.mu.Unlock()
		return nil, fmt.Errorf("sensors: %v is already started", k)
	}
	s.subs[k] = fn
	s.mu.Unlock()
	if !jniBool(int(C.meui_android_sensor_start(C.int(code), C.int(rate)))) {
		s.mu.Lock()
		delete(s.subs, k)
		s.mu.Unlock()
		return nil, fmt.Errorf("sensors: Android could not start %v", k)
	}
	stop := func() {
		s.mu.Lock()
		delete(s.subs, k)
		s.mu.Unlock()
		_, _ = C.meui_android_sensor_stop(C.int(code)), 0
	}
	return stop, nil
}

func (a *App) Sensors() (platform.Sensors, bool) {
	for _, k := range []platform.SensorKind{
		platform.SensorAccelerometer, platform.SensorGyroscope,
		platform.SensorMagnetometer, platform.SensorStepCounter,
		platform.SensorBarometer,
	} {
		if androidSensorSet.Has(k) {
			return androidSensorSet, true
		}
	}
	return nil, false
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeSensorData
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeSensorData(env *C.JNIEnv, clazz C.jclass, kind C.jint, x C.jfloat, y C.jfloat, z C.jfloat) {
	k := platform.SensorKind(int(kind))
	sample := platform.SensorSample{
		Kind: k, X: float64(x), Y: float64(y), Z: float64(z), At: time.Now(),
	}
	platform.InvokeTask(func() {
		androidSensorSet.mu.Lock()
		fn := androidSensorSet.subs[k]
		androidSensorSet.mu.Unlock()
		if fn != nil {
			fn(sample)
		}
	})
}
