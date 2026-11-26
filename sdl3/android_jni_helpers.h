/*
 * Shared C helpers for the Android JNI bridge.
 *
 * Every cgo file compiles its own preamble, so these are `static`: each
 * translation unit that includes this header gets its own copy, with no link
 * collision and no source duplication.
 *
 * The two accessors are dlopened rather than linked, because SDL3 itself is
 * dlopened by the renderer. SDL owns thread attachment to the JVM, which is
 * exactly what we want to inherit.
 */

#ifndef MEUI_ANDROID_JNI_HELPERS_H
#define MEUI_ANDROID_JNI_HELPERS_H

#include <jni.h>
#include <dlfcn.h>
#include <stdlib.h>

static void* meui_sdl_handle(void) {
	static void* h = NULL;
	if (h == NULL) {
		h = dlopen("libSDL3.so", RTLD_NOW | RTLD_GLOBAL);
	}
	return h;
}

static JNIEnv* meui_jni_env(void) {
	static JNIEnv* (*get_env)(void) = NULL;
	if (get_env == NULL) {
		void* h = meui_sdl_handle();
		if (h == NULL) return NULL;
		get_env = (JNIEnv* (*)(void))dlsym(h, "SDL_GetAndroidJNIEnv");
		if (get_env == NULL) return NULL;
	}
	return get_env();
}

static jobject meui_android_activity(void) {
	static jobject (*get_activity)(void) = NULL;
	if (get_activity == NULL) {
		void* h = meui_sdl_handle();
		if (h == NULL) return NULL;
		get_activity = (jobject (*)(void))dlsym(h, "SDL_GetAndroidActivity");
		if (get_activity == NULL) return NULL;
	}
	return get_activity();
}

/*
 * The class comes from the activity OBJECT: FindClass on a native thread cannot
 * see application classes, so it would fail for ours.
 */
static jclass meui_activity_class(JNIEnv* env) {
	jobject activity = meui_android_activity();
	if (activity == NULL) return NULL;
	return (*env)->GetObjectClass(env, activity);
}

/* Return codes shared by the call helpers below. */
#define MEUI_JNI_NO_ACTIVITY (-2)
#define MEUI_JNI_FAILED      (-3)

/*
 * meui_clear_exception reports and clears a pending Java exception.
 *
 * Never swallow one silently: a method that throws (a missing permission, most
 * often) returns exactly the same "false" as a genuine no, and the bug reads as
 * a device with no network forever. ExceptionDescribe writes the stack to
 * logcat.
 */
static int meui_clear_exception(JNIEnv* env) {
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionDescribe(env);
		(*env)->ExceptionClear(env);
		return 1;
	}
	return 0;
}

/* meui_call_bool calls a static no-argument method returning boolean. */
static int meui_call_bool(const char* name) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, name, "()Z");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}

/* meui_call_int calls a static no-argument method returning int. */
static int meui_call_int(const char* name) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, name, "()I");
	if (mid == NULL) { meui_clear_exception(env); return MEUI_JNI_FAILED; }
	jint r = (*env)->CallStaticIntMethod(env, cls, mid);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return (int)r;
}

/* meui_call_int_str calls a static (String) method returning int. */
static int meui_call_int_str(const char* name, const char* arg) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, name, "(Ljava/lang/String;)I");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring a = (*env)->NewStringUTF(env, arg);
	if (a == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jint r = (*env)->CallStaticIntMethod(env, cls, mid, a);
	(*env)->DeleteLocalRef(env, a);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return (int)r;
}

/* meui_call_bool_str calls a static (String) method returning boolean. */
static int meui_call_bool_str(const char* name, const char* arg) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, name, "(Ljava/lang/String;)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring a = (*env)->NewStringUTF(env, arg);
	if (a == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, a);
	(*env)->DeleteLocalRef(env, a);
	if (meui_clear_exception(env)) return MEUI_JNI_FAILED;
	return r ? 1 : 0;
}

#endif /* MEUI_ANDROID_JNI_HELPERS_H */
