//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static char* meui_jstring_dup(JNIEnv* env, jstring s) {
	if (env == NULL || s == NULL) return NULL;
	const char* c = (*env)->GetStringUTFChars(env, s, NULL);
	if (c == NULL) return NULL;
	char* out = strdup(c);
	(*env)->ReleaseStringUTFChars(env, s, c);
	return out;
}

static char* meui_android_initial_deeplink(void) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return NULL;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return NULL;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "initialDeepLink",
		"()Ljava/lang/String;");
	if (mid == NULL) { meui_clear_exception(env); return NULL; }
	jstring s = (jstring)(*env)->CallStaticObjectMethod(env, cls, mid);
	if (meui_clear_exception(env) || s == NULL) return NULL;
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
	"sync"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidDeepLinks struct{}

type deepLinkBroker struct {
	mu   sync.Mutex
	subs map[int]func(string)
	next int
}

var androidLinks = &deepLinkBroker{subs: map[int]func(string){}}

func (b *deepLinkBroker) OnLink(fn func(string)) func() {
	if fn == nil {
		return func() {}
	}
	b.mu.Lock()
	id := b.next
	b.next++
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func (b *deepLinkBroker) deliver(url string) {
	b.mu.Lock()
	subs := make([]func(string), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn(url)
	}
}

func (androidDeepLinks) Initial() string {
	p := C.meui_android_initial_deeplink()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func (androidDeepLinks) OnLink(fn func(string)) func() { return androidLinks.OnLink(fn) }

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeDeepLink
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeDeepLink(env *C.JNIEnv, clazz C.jclass, url C.jstring) {
	if url == 0 {
		return
	}
	p := C.meui_jstring_dup(env, url)
	if p == nil {
		return
	}
	s := C.GoString(p)
	C.free(unsafe.Pointer(p))
	platform.InvokeTask(func() { androidLinks.deliver(s) })
}

func (a *App) DeepLinks() (platform.DeepLinks, bool) { return androidDeepLinks{}, true }
