//go:build android

package sdl3

/*
#include "android_jni_helpers.h"
#include <stdlib.h>
#include <string.h>

static int meui_android_accessibility_enabled(void) {
	return meui_call_bool("accessibilityEnabled");
}

static int meui_android_announce(const char* message) {
	return meui_call_bool_str("announce", message);
}

static int meui_android_set_accessibility_nodes(const char* data) {
	return meui_call_bool_str("setAccessibilityNodes", data);
}

static char* meui_a11y_jstring_dup(JNIEnv* env, jstring s) {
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
	"strings"
	"sync"
	"unsafe"

	"github.com/sixnineone/meui/platform"
)

type androidAccessibility struct{}

type a11yBroker struct {
	mu   sync.Mutex
	subs map[int]func(string)
	next int
}

var androidA11y = &a11yBroker{subs: map[int]func(string){}}

func (b *a11yBroker) OnAction(fn func(string)) func() {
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

func (b *a11yBroker) deliver(id string) {
	b.mu.Lock()
	subs := make([]func(string), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn(id)
	}
}

func (androidAccessibility) Enabled() bool { return jniBool(callBool("accessibilityEnabled")) }

func (androidAccessibility) Announce(message string) error {
	cs := C.CString(message)
	defer C.free(unsafe.Pointer(cs))
	if !jniBool(int(C.meui_android_announce(cs))) {
		return fmt.Errorf("accessibility: Android could not announce the message")
	}
	return nil
}

func (androidAccessibility) SetNodes(nodes []platform.AccessibilityNode) error {
	var b strings.Builder
	for _, n := range nodes {
		clean := func(s string) string {
			s = strings.ReplaceAll(s, "\t", " ")
			s = strings.ReplaceAll(s, "\n", " ")
			return s
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%.0f\t%.0f\t%.0f\t%.0f\t", clean(n.ID), clean(n.Label), clean(n.Role),
			n.Bounds.X, n.Bounds.Y, n.Bounds.Width, n.Bounds.Height)
		if n.Clickable {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
		b.WriteByte('\n')
	}
	cs := C.CString(b.String())
	defer C.free(unsafe.Pointer(cs))
	if !jniBool(int(C.meui_android_set_accessibility_nodes(cs))) {
		return fmt.Errorf("accessibility: Android could not set the virtual tree")
	}
	return nil
}

func (androidAccessibility) OnAction(fn func(string)) func() { return androidA11y.OnAction(fn) }

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeAccessibilityAction
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeAccessibilityAction(env *C.JNIEnv, clazz C.jclass, id C.jstring) {
	if id == 0 {
		return
	}
	p := C.meui_a11y_jstring_dup(env, id)
	if p == nil {
		return
	}
	s := C.GoString(p)
	C.free(unsafe.Pointer(p))
	platform.InvokeTask(func() { androidA11y.deliver(s) })
}

func (a *App) Accessibility() (platform.Accessibility, bool) { return androidAccessibility{}, true }
