package window

// Touch gesture recognition on top of the touch→mouse compat shim
// (mobile assessment M2: "Window-level gesture recognizers → synthetic
// mouse events"). Recognized gestures:
//
//   - long-press: finger held ≥ LongPressDelay within LongPressSlop
//     → left press is cancelled and a right-button press is delivered,
//     which opens context menus on touch devices for free.
//   - fling: finger released while moving faster than FlingStartVel
//     → synthetic wheel events with exponential decay keep the content
//     scrolling (momentum). Any new touch stops the fling.
//
// Everything feeds the normal handle() path, so widgets need no
// touch-specific code.

import (
	"math"
	"time"

	mobilegles "github.com/sixnineone/meui-render-gl"
)

const (
	// LongPressDelay is how long a finger must be held, without moving
	// beyond LongPressSlop, before a long-press fires.
	LongPressDelay = 500 * time.Millisecond
	// LongPressSlop is the maximum finger travel (px) during a hold for
	// it to still count as a long-press.
	LongPressSlop = float32(8)
	// FlingStartVel is the minimum release velocity (px/s) that starts
	// a fling.
	FlingStartVel = float32(300)
	// FlingStopVel is the velocity below which an active fling ends.
	FlingStopVel = float32(60)
	// FlingDecay is the per-second velocity multiplier (0.92^60 ≈ 0.006
	// per second of coasting at 60 fps feel).
	FlingDecay = float32(0.02)
	// WheelPxPerNotch matches the wheel-to-pixel scale widgets use
	// (e.g. MarkdownView scrolls dy*24 px per wheel notch).
	WheelPxPerNotch = float32(24)
)

// gestureState tracks an in-progress touch for long-press detection.
type gestureState struct {
	downX, downY   float32
	downTime       time.Time
	moved          bool
	longPressFired bool
}

// flingState tracks an active momentum scroll.
type flingState struct {
	active bool
	vel    float32 // px/s along y (negative = finger moving up)
	x, y   float32 // wheel delivery position
}

// gstate holds the window's recognizer state.
type gestureRecognizer struct {
	st    gestureState
	fling flingState
	// velocity smoothing
	lastX, lastY   float32
	lastTime       time.Time
	velSmoothed    float32
	haveLastSample bool
}

func newGestureRecognizer() *gestureRecognizer {
	return &gestureRecognizer{}
}

// onTouchDown begins tracking; returns true if it stopped an active fling.
func (g *gestureRecognizer) onTouchDown(x, y float32, now time.Time) bool {
	g.st = gestureState{downX: x, downY: y, downTime: now}
	g.lastX, g.lastY, g.lastTime = x, y, now
	g.velSmoothed = 0
	g.haveLastSample = false
	stopped := g.fling.active
	g.fling.active = false
	return stopped
}

// onTouchMove updates tracking and velocity; returns true when the move
// cancels a pending long-press (travel beyond slop).
func (g *gestureRecognizer) onTouchMove(x, y float32, now time.Time) bool {
	if g.haveLastSample {
		dt := now.Sub(g.lastTime).Seconds()
		if dt > 0 {
			instV := (y - g.lastY) / float32(dt)
			g.velSmoothed = g.velSmoothed*0.7 + instV*0.3
		}
	}
	g.lastX, g.lastY, g.lastTime = x, y, now
	g.haveLastSample = true
	dx := x - g.st.downX
	dy := y - g.st.downY
	if dx*dx+dy*dy > LongPressSlop*LongPressSlop {
		if !g.st.moved {
			g.st.moved = true
			return !g.st.longPressFired
		}
	}
	return false
}

// onTouchUp ends tracking; returns the release velocity (px/s) for
// fling detection.
func (g *gestureRecognizer) onTouchUp(now time.Time) float32 {
	return g.velSmoothed
}

// shouldLongPress reports whether a long-press fires this frame.
func (g *gestureRecognizer) shouldLongPress(now time.Time) bool {
	return !g.st.longPressFired && !g.st.moved &&
		now.Sub(g.st.downTime) >= LongPressDelay
}

// startFling begins momentum scrolling with the release velocity.
func (g *gestureRecognizer) startFling(vel float32, x, y float32) {
	if vel > -FlingStartVel && vel < FlingStartVel {
		return
	}
	g.fling = flingState{active: true, vel: vel, x: x, y: y}
}

// tickFling advances the fling by dt seconds and returns the synthetic
// wheel delta (WheelY notches) for this frame, or 0 when idle/finished.
func (g *gestureRecognizer) tickFling(dt float32) float32 {
	if !g.fling.active {
		return 0
	}
	g.fling.vel *= powf(FlingDecay, dt)
	if g.fling.vel > -FlingStopVel && g.fling.vel < FlingStopVel {
		g.fling.active = false
		return 0
	}
	return g.fling.vel * dt / WheelPxPerNotch
}

func (g *gestureRecognizer) flingPos() (float32, float32) {
	return g.fling.x, g.fling.y
}

func (g *gestureRecognizer) markLongPressFired() {
	g.st.longPressFired = true
}

// powf returns base^exp for base > 0.
func powf(base, exp float32) float32 {
	return float32(math.Pow(float64(base), float64(exp)))
}

// tickGestures is the per-frame pump: fires a pending long-press and
// advances fling momentum, delivering synthetic events through handle().
func (w *Window) tickGestures(now time.Time) {
	if w.gest == nil {
		return
	}
	dt := float32(0)
	if !w.lastTick.IsZero() {
		dt = float32(now.Sub(w.lastTick).Seconds())
	}
	w.lastTick = now
	if dt <= 0 || dt > 0.5 {
		// First frame, paused, or huge gap — skip momentum this frame.
		dt = 0
	}

	if w.touchActive && w.gest.shouldLongPress(now) {
		w.gest.markLongPressFired()
		// Cancel the pending left press, then press the right button —
		// context menus open on long-press exactly like a right-click.
		w.handleTouchAsMouse(mobilegles.EventMouseUp, w.gest.st.downX, w.gest.st.downY)
		w.handle(mobilegles.Event{
			Type:   mobilegles.EventMouseDown,
			X:      w.gest.st.downX,
			Y:      w.gest.st.downY,
			Button: mobilegles.ButtonRight,
			Mod:    w.mod,
		})
	}

	if dt > 0 && w.gest.fling.active {
		if wy := w.gest.tickFling(dt); wy != 0 {
			x, y := w.gest.flingPos()
			w.handle(mobilegles.Event{
				Type:   mobilegles.EventMouseWheel,
				X:      x,
				Y:      y,
				WheelY: wy,
				Mod:    w.mod,
			})
		}
	}
}
