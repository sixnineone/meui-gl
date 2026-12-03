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

static int meui_android_network_ensure(void) {
	return meui_call_bool("ensureNetworkCallback");
}

static int meui_android_network_type(void) {
	return meui_call_int("networkType");
}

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

static int meui_share_uri(const char* uri, const char* text) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "shareUri",
		"(Ljava/lang/String;Ljava/lang/String;)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring u = (*env)->NewStringUTF(env, uri);
	jstring t = (*env)->NewStringUTF(env, text);
	if (u == NULL || t == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, u, t);
	(*env)->DeleteLocalRef(env, u);
	(*env)->DeleteLocalRef(env, t);
	if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	return r ? 1 : 0;
}

static int meui_notify_ex(const char* title, const char* body, int id,
		const char* channel, int importance, const char* data,
		const char* action_titles, const char* action_data) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "notifyEx",
		"(Ljava/lang/String;Ljava/lang/String;ILjava/lang/String;ILjava/lang/String;Ljava/lang/String;Ljava/lang/String;)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jstring t = (*env)->NewStringUTF(env, title);
	jstring b = (*env)->NewStringUTF(env, body);
	jstring c = (*env)->NewStringUTF(env, channel);
	jstring d = (*env)->NewStringUTF(env, data);
	jstring at = (*env)->NewStringUTF(env, action_titles);
	jstring ad = (*env)->NewStringUTF(env, action_data);
	if (t == NULL || b == NULL || c == NULL || d == NULL || at == NULL || ad == NULL) {
		(*env)->ExceptionClear(env);
		return MEUI_JNI_FAILED;
	}
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, t, b, (jint)id, c, (jint)importance, d, at, ad);
	(*env)->DeleteLocalRef(env, t);
	(*env)->DeleteLocalRef(env, b);
	(*env)->DeleteLocalRef(env, c);
	(*env)->DeleteLocalRef(env, d);
	(*env)->DeleteLocalRef(env, at);
	(*env)->DeleteLocalRef(env, ad);
	if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	return r ? 1 : 0;
}

static int meui_cancel_notification(int id) {
	JNIEnv* env = meui_jni_env();
	if (env == NULL) return MEUI_JNI_FAILED;
	jclass cls = meui_activity_class(env);
	if (cls == NULL) return MEUI_JNI_NO_ACTIVITY;
	jmethodID mid = (*env)->GetStaticMethodID(env, cls, "cancelNotification", "(I)Z");
	if (mid == NULL) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	jboolean r = (*env)->CallStaticBooleanMethod(env, cls, mid, (jint)id);
	if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return MEUI_JNI_FAILED; }
	return r ? 1 : 0;
}
*/
import "C"

import (
	"fmt"
	"log"
	"strings"
	"sync"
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

var androidNetwork = &networkBroker{subs: map[int]func(platform.ConnectivityInfo){}}

type networkBroker struct {
	mu       sync.Mutex
	last     platform.ConnectivityInfo
	haveLast bool
	subs     map[int]func(platform.ConnectivityInfo)
	next     int
}

func (b *networkBroker) set(info platform.ConnectivityInfo) {
	b.mu.Lock()
	if b.haveLast && b.last == info {
		b.mu.Unlock()
		return
	}
	b.last, b.haveLast = info, true
	subs := make([]func(platform.ConnectivityInfo), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn(info)
	}
}

func (b *networkBroker) OnChange(fn func(platform.ConnectivityInfo)) func() {
	if fn == nil {
		return func() {}
	}
	_ = jniBool(callBool("ensureNetworkCallback"))
	current := androidNetworkInfo()
	b.mu.Lock()
	id := b.next
	b.next++
	b.subs[id] = fn
	b.mu.Unlock()
	fn(current)
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func androidNetworkType(v int) platform.NetworkType {
	switch v {
	case 1:
		return platform.NetworkNone
	case 2:
		return platform.NetworkWiFi
	case 3:
		return platform.NetworkCellular
	case 4:
		return platform.NetworkEthernet
	case 5:
		return platform.NetworkVPN
	case 6:
		return platform.NetworkOther
	default:
		return platform.NetworkUnknown
	}
}

func androidNetworkInfo() platform.ConnectivityInfo {
	return platform.ConnectivityInfo{
		Online:  jniBool(callBool("networkOnline")),
		Metered: jniBool(callBool("networkMetered")),
		Type:    androidNetworkType(int(C.meui_android_network_type())),
	}
}

// Online reads the active network's capabilities. Both answers come from the
// same connection manager, so they are consistent with each other.
func (androidConnectivity) Online() (bool, bool) {
	return jniBool(callBool("networkOnline")), jniBool(callBool("networkMetered"))
}

func (androidConnectivity) Info() platform.ConnectivityInfo { return androidNetworkInfo() }

func (androidConnectivity) OnChange(fn func(platform.ConnectivityInfo)) func() {
	return androidNetwork.OnChange(fn)
}

//export Java_dev_flipmode_meui_platform_MeuiActivity_nativeConnectivityChanged
func Java_dev_flipmode_meui_platform_MeuiActivity_nativeConnectivityChanged(env *C.JNIEnv, clazz C.jclass, online C.jint, metered C.jint, typ C.jint) {
	info := platform.ConnectivityInfo{
		Online:  online != 0,
		Metered: metered != 0,
		Type:    androidNetworkType(int(typ)),
	}
	// The callback arrives on a binder/main thread; subscribers are promised the
	// UI thread, so marshal rather than touching their state from here.
	platform.InvokeTask(func() { androidNetwork.set(info) })
}

// --- sharing --------------------------------------------------------------

type androidShare struct{}

func (androidShare) File(ref platform.FileRef, text string) error {
	if ref.Scheme() != "uri" {
		return fmt.Errorf("share: Android can share a picked content:// file, not a path")
	}
	cu := C.CString(ref.URI())
	ct := C.CString(text)
	defer C.free(unsafe.Pointer(cu))
	defer C.free(unsafe.Pointer(ct))
	switch int(C.meui_share_uri(cu, ct)) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("share: no Android activity yet")
	default:
		return fmt.Errorf("share: the platform refused to open a chooser")
	}
}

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
	channel := n.Channel
	if channel == "" {
		channel = "meui.default"
	}
	imp := 1
	switch n.Importance {
	case platform.NotificationLow:
		imp = 0
	case platform.NotificationHigh:
		imp = 2
	}
	titles := make([]string, 0, len(n.Actions))
	datas := make([]string, 0, len(n.Actions))
	for _, a := range n.Actions {
		titles = append(titles, strings.ReplaceAll(a.Title, "\n", " "))
		datas = append(datas, strings.ReplaceAll(a.Data, "\n", " "))
	}
	ct := C.CString(n.Title)
	cb := C.CString(n.Body)
	cc := C.CString(channel)
	cd := C.CString(n.Data)
	cat := C.CString(strings.Join(titles, "\n"))
	cad := C.CString(strings.Join(datas, "\n"))
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cb))
	defer C.free(unsafe.Pointer(cc))
	defer C.free(unsafe.Pointer(cd))
	defer C.free(unsafe.Pointer(cat))
	defer C.free(unsafe.Pointer(cad))
	switch int(C.meui_notify_ex(ct, cb, C.int(n.ID), cc, C.int(imp), cd, cat, cad)) {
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

func (androidNotifications) Cancel(id int) error {
	switch int(C.meui_cancel_notification(C.int(id))) {
	case 1:
		return nil
	case int(C.MEUI_JNI_NO_ACTIVITY):
		return fmt.Errorf("notifications: no Android activity yet")
	default:
		return fmt.Errorf("notifications: Android refused to cancel the notification")
	}
}

// --- accessors ------------------------------------------------------------

func (a *App) Connectivity() (platform.Connectivity, bool) { return androidConnectivity{}, true }
func (a *App) Share() (platform.Share, bool)               { return androidShare{}, true }
func (a *App) Notifications() (platform.Notifications, bool) {
	return androidNotifications{}, true
}
