package sdl3

import (
	"sync"

	"github.com/sixnineone/meui/platform"
	mobilegles "github.com/sixnineone/meui-render-gl"
)

// lifecycleBroker is the process-wide application state. SDL delivers lifecycle
// events through the ordinary event pump; each window forwards them here and to
// its own SetOnLifecycle hook, so an app can subscribe once through App.Lifecycle
// or per window if it prefers the lower-level contract.
type lifecycleBroker struct {
	mu    sync.Mutex
	state platform.LifecycleState
	subs  map[int]func(platform.LifecycleState)
	next  int
}

var appLifecycle = &lifecycleBroker{
	state: platform.LifecycleActive,
	subs:  map[int]func(platform.LifecycleState){},
}

func (b *lifecycleBroker) State() platform.LifecycleState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *lifecycleBroker) OnChange(fn func(platform.LifecycleState)) func() {
	if fn == nil {
		return func() {}
	}
	b.mu.Lock()
	id := b.next
	b.next++
	b.subs[id] = fn
	state := b.state
	b.mu.Unlock()

	fn(state)
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func (b *lifecycleBroker) set(state platform.LifecycleState) {
	b.mu.Lock()
	if b.state == state {
		b.mu.Unlock()
		return
	}
	b.state = state
	subs := make([]func(platform.LifecycleState), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn(state)
	}
}

// Lifecycle returns the application lifecycle broker. It is always available on
// SDL3; a desktop simply never receives a background transition.
func (a *App) Lifecycle() (platform.Lifecycle, bool) { return appLifecycle, true }

func (w *Window) emitLifecycle(ev platform.LifecycleEvent, state platform.LifecycleState) {
	appLifecycle.set(state)
	if w.onLifecycle != nil {
		w.onLifecycle(ev)
	}
}

var lifecycleWindowsMu sync.Mutex
var lifecycleWindows = map[*Window]struct{}{}

func registerLifecycleWindow(w *Window) {
	if w == nil {
		return
	}
	lifecycleWindowsMu.Lock()
	lifecycleWindows[w] = struct{}{}
	lifecycleWindowsMu.Unlock()
}

func dispatchLifecycleEvent(le platform.LifecycleEvent, state platform.LifecycleState) {
	appLifecycle.set(state)
	lifecycleWindowsMu.Lock()
	windows := make([]*Window, 0, len(lifecycleWindows))
	for w := range lifecycleWindows {
		windows = append(windows, w)
	}
	lifecycleWindowsMu.Unlock()
	for _, w := range windows {
		if w.onLifecycle != nil {
			w.onLifecycle(le)
		}
	}
}

func dispatchAppEvent(ev mobilegles.Event) {
	platform.InvokeTask(func() {
		switch ev.Type {
		case mobilegles.EventAppPause:
			dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecyclePause}, platform.LifecycleBackground)
		case mobilegles.EventAppResume:
			dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleResume}, platform.LifecycleActive)
		case mobilegles.EventAppLowMemory:
			dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleLowMemory}, appLifecycle.State())
		case mobilegles.EventAppTerminating:
			dispatchLifecycleEvent(platform.LifecycleEvent{Kind: platform.LifecycleDestroy}, platform.LifecycleTerminating)
		case mobilegles.EventOrientationChanged:
			appOrientation.set(orientationFromSDL(ev.Orientation))
		}
	})
}

func init() {
	mobilegles.SetAppEventHandler(dispatchAppEvent)
}
