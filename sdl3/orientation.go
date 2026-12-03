package sdl3

import (
	"sync"

	"github.com/sixnineone/meui/platform"
)

// orientationBroker is the process-wide display orientation service. SDL
// delivers a change as SDL_EVENT_DISPLAY_ORIENTATION; the window wrapper
// forwards it here, and mobile.Services subscribes through App.Orientation.
type orientationBroker struct {
	mu    sync.Mutex
	state platform.Orientation
	known bool
	subs  map[int]func(platform.Orientation)
	next  int
}

var appOrientation = &orientationBroker{
	subs: map[int]func(platform.Orientation){},
}

func (o *orientationBroker) Current() platform.Orientation {
	o.mu.Lock()
	if o.known {
		s := o.state
		o.mu.Unlock()
		return s
	}
	o.mu.Unlock()

	s := sdlOrientationValue()
	o.mu.Lock()
	if !o.known {
		o.state, o.known = s, true
	}
	s = o.state
	o.mu.Unlock()
	return s
}

func (o *orientationBroker) OnChange(fn func(platform.Orientation)) func() {
	if fn == nil {
		return func() {}
	}
	current := o.Current()
	o.mu.Lock()
	id := o.next
	o.next++
	o.subs[id] = fn
	o.mu.Unlock()
	fn(current)
	return func() {
		o.mu.Lock()
		delete(o.subs, id)
		o.mu.Unlock()
	}
}

func (o *orientationBroker) set(v platform.Orientation) {
	o.mu.Lock()
	if o.known && o.state == v {
		o.mu.Unlock()
		return
	}
	o.state, o.known = v, true
	subs := make([]func(platform.Orientation), 0, len(o.subs))
	for _, fn := range o.subs {
		subs = append(subs, fn)
	}
	o.mu.Unlock()
	for _, fn := range subs {
		fn(v)
	}
}

func (a *App) Orientation() (platform.OrientationService, bool) {
	return appOrientation, true
}

func orientationFromSDL(v int) platform.Orientation {
	switch v {
	case 1:
		return platform.OrientationLandscape
	case 2:
		return platform.OrientationLandscapeFlipped
	case 3:
		return platform.OrientationPortrait
	case 4:
		return platform.OrientationPortraitFlipped
	default:
		return platform.OrientationUnknown
	}
}
