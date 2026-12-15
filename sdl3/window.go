package sdl3

import (
	"fmt"
	"log"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/sixnineone/meui-gl/window"
	mobilegles "github.com/sixnineone/meui-render-gl"
	"github.com/sixnineone/meui/graphics"
	"github.com/sixnineone/meui/keymap"
	"github.com/sixnineone/meui/platform"
)

// Window is a shim around internal/window.Window that accepts a
// meui.Panel (or any platform.Drawable) as its content and runs the OS event
// loop. Created by NewWindow, configured by SetContentRect /
// SetContent / Show, and driven by Start.
type Window struct {
	w       *window.Window
	title   string
	rect    graphics.Rect
	content platform.Drawable
	sink    platform.Sink
	scale   float32

	// pressed mouse buttons (bitmask of 1<<button) — synthesizes
	// mouseDrag from move events while a button is held.
	pressedButtons int

	// FRAME-3 raster thread (MEUI_RASTER_THREAD=1): jobs are handed
	// from the UI thread (which only records) to a dedicated goroutine
	// that MakeCurrents this window's context, replays, flushes and
	// swaps. One frame in flight: the UI thread waits for completion
	// before returning from the frame, so the context is never touched
	// by two threads at once.
	rasterOnce sync.Once
	rasterJobs chan rasterJob
	// rasterPending holds done chans of handed-off frames (oldest
	// first), capped at 2 in flight (one replaying + one queued):
	// the UI thread records frame N+1 while the raster goroutine
	// replays N. Guarded by rasterMu.
	rasterMu      sync.Mutex
	rasterPending []chan struct{}

	// lastCursorLogged is the last cursor name reported under
	// MEUI_CURSOR_DEBUG (spam control); lastMouseX/Y is the pointer position
	// the change is attributed to.
	lastCursorLogged string
	lastMouseX       float32
	lastMouseY       float32

	// frame-indexed replay: one recorded event is pushed per rendered
	// frame — deterministic regardless of FPS.
	replayPending []platform.RecordedEvent
	replayIdx     int
	replayNative  *mobilegles.Window
	titleBar      platform.TitleBar
	windowRadius  float32 // >0: rounded window corners (transparent surface)
	windowTopOnly bool    // round only the top corners (GNOME headerbar style)

	resizeEdge    uint32 // active manual resize (mobilegles.Edge* mask)
	resizeStartX  float32
	resizeStartY  float32
	resizeStartW  int32
	resizeStartH  int32
	resizeStartPX int32 // window position at drag start (left/top resize)
	resizeStartPY int32
	resizeStartGX float32 // mouse (SCREEN coords) at resize start
	resizeStartGY float32
	resizeLastPX  int32 // last sent geometry (change-gated requests)
	resizeLastPY  int32
	resizeLastW   int32
	resizeLastH   int32
	barDrag       bool  // manual title-bar move in progress (X11 path)
	barDragPX     int32 // window position at bar-drag start
	barDragPY     int32
	barDragMX     float32 // mouse (SCREEN coords) at bar-drag start
	barDragMY     float32

	lastContentW int32
	lastContentH int32

	titleBarVisible bool // false = fullscreen/kiosk: no bar, no offsets

	// Last text-input state pushed to the OS. The toolkit owns focus; this
	// adapter owns the OS call, and it only calls when the state CHANGES —
	// calling SDL_StartTextInput every frame would re-raise the keyboard forever.
	textInputActive bool
	textInputArea   graphics.Rect
	textInputProps  platform.TextInputProps

	// Last safe-area insets, so the hook fires on CHANGE only.
	insets     platform.Insets
	fullscreen bool // fullscreen state: Esc exits instead of closing

	// Optional platform hooks (design §5.3). Desktop does not dispatch the
	// lifecycle/insets hooks; they exist so mobile backends slot in without
	// a signature change.
	onClose     func() bool
	onResize    func(graphics.Size)
	onLifecycle func(platform.LifecycleEvent)
	onInsets    func(platform.Insets)
}

func (w *Window) lastContentSize() (int32, int32) { return w.lastContentW, w.lastContentH }
func (w *Window) storeContentSize(w2, h2 int32)   { w.lastContentW, w.lastContentH = w2, h2 }

// NewWindow creates a new OS window with default size 1280x720.
// Returns a *Window compatible with the meui demo's usage:
//
//	wnd, err := meuishim.NewWindow("Title")
//	wnd.SetContentRect(...)
//	wnd.SetContent(panel)
//	wnd.Show()
//
// The actual run loop is started by Start. The most recently
// created Window is the one that Start drives.
func NewWindow(title string) (*Window, error) {
	win, err := window.New(
		window.Title(title),
		window.WindowSize(1280, 720),
		window.BackgroundColor(mobilegles.Color(graphics.RGBA(0x1a, 0x1a, 0x2e, 0xff))),
	)
	if err != nil {
		return nil, err
	}
	w := &Window{
		w:     win,
		title: title,
		rect:  graphics.NewRect(0, 0, 1280, 720),
	}
	trackWindow(w)
	return w, nil
}

// NewWindowSized creates a window at an explicit pixel size (the QML
// Window's width/height). Needed because the window layer has no
// runtime resize yet — SetContentRect alone only records the rect.
func NewWindowSized(title string, width, height int32) (*Window, error) {
	if width <= 0 {
		width = 1280
	}
	if height <= 0 {
		height = 720
	}
	win, err := window.New(
		window.Title(title),
		window.WindowSize(width, height),
		window.BackgroundColor(mobilegles.Color(graphics.RGBA(0x1a, 0x1a, 0x2e, 0xff))),
	)
	if err != nil {
		return nil, err
	}
	w := &Window{
		w:     win,
		title: title,
		rect:  graphics.NewRect(0, 0, float32(width), float32(height)),
	}
	w.SetTitle(title)
	trackWindow(w)
	return w, nil
}

// OpenWindowAsync creates an ADDITIONAL OS window on a new locked
// goroutine: the window's GL context is created and made current on
// that thread and stays there for the window's lifetime (contexts
// must never move between threads on EGL/GLX). setup runs on the
// window's thread before the loop starts.
func OpenWindowAsync(title string, width, height int32, setup func(*Window)) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		wnd, err := NewWindowNamed(title, width, height)
		if err != nil {
			return
		}
		if setup != nil {
			setup(wnd)
		}
		wnd.Show()
		// Drive THIS window's frames on the thread that created its
		// GL context — contexts never move threads. The global SDL
		// pump stays with the pump-owner (primary) window; events
		// route here by windowID.
		var frames int
		last := time.Now()
		for !wnd.w.IsClosed() {
			wnd.w.RunFrame(&frames, &last)
		}
		// Release the OS surface/context on this thread before the
		// registry entry disappears — Close only flags the window.
		wnd.w.Destroy()
		dropWindow(wnd)
	}()
}

// NewWindowNamed opens an ADDITIONAL OS window (multi-window apps).
// The first window must have been created via NewWindow/NewWindowSized
// so the GL renderer is initialized. All windows are driven by Start's
// composite loop; the app exits when the LAST window closes.
func NewWindowNamed(title string, width, height int32) (*Window, error) {
	win, err := window.NewWindowNamed(title, width, height,
		window.BackgroundColor(mobilegles.Color(graphics.RGBA(0x1a, 0x1a, 0x2e, 0xff))),
	)
	if err != nil {
		return nil, err
	}
	w := &Window{
		w:     win,
		title: title,
		rect:  graphics.NewRect(0, 0, float32(width), float32(height)),
	}
	w.SetTitle(title)
	trackWindow(w)
	return w, nil
}

// openAdditionalWindow opens window 2..N of a multi-window app.
//
// Creation happens INLINE on the calling thread, which must be the UI thread —
// App.CreateWindow is called from main, which is that thread. mobilegles'
// queued path (OpenWindowNamed) registers the work on the primary's task queue
// and blocks until it runs, so calling it from the UI thread deadlocks: the only
// thread that could drain the queue is the one blocked waiting. Creating inline
// also keeps every window's context on the UI thread, which is what lets the
// composite loop in Start paint all of them from one thread.
func openAdditionalWindow(title string, width, height int32) (*Window, error) {
	if primary() == nil {
		// No primary yet: this is the first window.
		return NewWindowSized(title, width, height)
	}
	return NewWindowNamedInline(title, width, height)
}

// NewWindowNamedInline is NewWindowNamed for a caller that is already ON the UI
// thread: it creates the window and its context inline on this thread instead of
// queueing the work and blocking on it (which would deadlock, since only this
// thread drains that queue). Keeping the context here is also what lets Start's
// composite loop paint every window from one thread.
func NewWindowNamedInline(title string, width, height int32) (*Window, error) {
	win, err := window.NewWindowNamedInline(title, width, height,
		window.BackgroundColor(mobilegles.Color(graphics.RGBA(0x1a, 0x1a, 0x2e, 0xff))),
	)
	if err != nil {
		return nil, err
	}
	w := &Window{
		w:     win,
		title: title,
		rect:  graphics.NewRect(0, 0, float32(width), float32(height)),
	}
	w.SetTitle(title)
	trackWindow(w)
	return w, nil
}

// Minimize/Maximize/Restore drive the OS window state (custom
// title-bar buttons).
func (w *Window) Minimize() {
	if w != nil {
		eventDebug("Minimize")
		w.w.Minimize()
	}
}
func (w *Window) Maximize() {
	if w != nil {
		eventDebug("Maximize")
		w.w.Maximize()
	}
}
func (w *Window) Restore() {
	if w != nil {
		eventDebug("Restore")
		w.w.Restore()
	}
}

// Raise brings the window to the front, so a caller can focus a window that is
// already open rather than opening a second copy of it.
func (w *Window) Raise() {
	if w != nil {
		eventDebug("Raise")
		w.w.Raise()
	}
}

// ToggleMaximize maximizes the window, or restores it when already
// maximized — the title-bar maximize button behavior.
func (w *Window) ToggleMaximize() {
	if w != nil {
		eventDebug("ToggleMaximize")
		w.w.ToggleMaximize()
	}
}

// SetFullscreen toggles desktop fullscreen and hides/restores the
// title bar to match (fullscreen apps run chromeless by default).
func (w *Window) SetFullscreen(fullscreen bool) {
	if w == nil {
		return
	}
	eventDebug("SetFullscreen %v", fullscreen)
	w.fullscreen = fullscreen
	mobilegles.SetFullscreen(w.w.Native(), fullscreen)
	w.SetTitleBarVisible(!fullscreen)
}

// PostTask defers f to run on the render thread at the start of the
// next frame — the safe way to create windows (or call other SDL
// functions) from inside event callbacks.
func (w *Window) PostTask(f func()) {
	if w == nil || w.w == nil {
		return
	}
	w.w.Native().RegisterTask(f)
}

// Native returns the renderer window behind this adapter window. The adapter
// wraps the OS queries it needs (size, position, title), but a caller outside
// this package inspecting the *presented* result — a screen-level check, for
// instance — needs the handle itself, and SDL is the only source of a window's
// true screen position.
func (w *Window) Native() *mobilegles.Window {
	if w == nil || w.w == nil {
		return nil
	}
	return w.w.Native()
}

// Position returns the window's top-left corner in screen coordinates, as SDL
// knows it. This is the only trustworthy source for a window's screen
// placement: XWayland reports root-relative coordinates for these windows, so
// anything that crops a screen capture to a window must use this rather than
// the X geometry.
func (w *Window) Position() (int32, int32) {
	nw := w.Native()
	if nw == nil {
		return 0, 0
	}
	return mobilegles.WindowPos(nw)
}

// SetPosition moves the window's top-left corner to (x, y) in screen
// coordinates. The window manager may adjust the result, so read the placement
// back with Position rather than assuming it.
func (w *Window) SetPosition(x, y int32) {
	if w == nil || w.w == nil {
		return
	}
	mobilegles.MoveSDLWinBy(w.w.Native(), x, y)
}

// Width/Height return the window's LOGICAL size: the physical surface divided
// by the Android display density. Layout and frame geometry are in logical
// units; the draw path applies Scale() once.
func (w *Window) Width() int32 {
	if w == nil || w.w == nil {
		return 0
	}
	return int32(float32(w.w.Width()) / w.Scale())
}

func (w *Window) Height() int32 {
	if w == nil || w.w == nil {
		return 0
	}
	return int32(float32(w.w.Height()) / w.Scale())
}

// WaitClosed blocks until the window is closed.
func (w *Window) WaitClosed() {
	if w == nil {
		return
	}
	for !w.w.IsClosed() {
		time.Sleep(10 * time.Millisecond)
	}
}

// Title returns the window title.
func (w *Window) Title() string {
	if w == nil {
		return ""
	}
	return w.title
}

// SetTitle sets the window title, on the OS window as well as locally.
// SetIcon sets the OS window icon shown by the window manager and the taskbar.
// img is the toolkit's image convention (bottom-up, premultiplied); SDL wants
// top-down straight ARGB8888, so the rows are flipped and the alpha undone.
func (w *Window) SetIcon(img *graphics.Image) bool {
	if w == nil || w.w == nil || img == nil {
		return false
	}
	nw, nh := int(img.Width()), int(img.Height())
	if nw <= 0 || nh <= 0 {
		return false
	}
	// SDL's X11 backend stops publishing _NET_WM_ICON above roughly 144 px
	// (verified: 144 works, 148 is silently dropped). Scale into the safe 128
	// box; a taskbar icon does not need more.
	if nw > 128 || nh > 128 {
		scale := float32(128) / float32(nw)
		if nh > nw {
			scale = float32(128) / float32(nh)
		}
		img = img.Scaled(scale)
		nw, nh = int(img.Width()), int(img.Height())
		if nw <= 0 || nh <= 0 {
			return false
		}
	}
	pix := img.Pixels()
	if nh == 0 || nw > len(pix)/nh {
		return false
	}
	argb := make([]uint32, nw*nh)
	for y := 0; y < nh; y++ {
		src := pix[(nh-1-y)*nw : (nh-y)*nw]
		dst := argb[y*nw : (y+1)*nw]
		for x, p := range src {
			a := p >> 24
			if a == 0 {
				dst[x] = 0
				continue
			}
			r := (p >> 16 & 0xFF) * 255 / a
			g := (p >> 8 & 0xFF) * 255 / a
			b := (p & 0xFF) * 255 / a
			if r > 255 {
				r = 255
			}
			if g > 255 {
				g = 255
			}
			if b > 255 {
				b = 255
			}
			dst[x] = a<<24 | r<<16 | g<<8 | b
		}
	}
	return w.w.Native().SetIcon(argb, nw, nh)
}

func (w *Window) SetTitle(t string) {
	if w == nil {
		return
	}
	w.title = t
	if w.w != nil {
		if n := w.w.Native(); n != nil {
			n.SetTitle(t)
		}
	}
}

// SetBackgroundColor sets the framebuffer clear color. Mobile hosts use the
// theme's page color so the window painted around the safe-area content does
// not read as a black letterbox (the content tree itself still starts at the
// safe-area origin).
func (w *Window) SetBackgroundColor(c graphics.Color) {
	if w == nil || w.w == nil {
		return
	}
	w.w.Background = mobilegles.Color(c)
}

// ContentRect returns the content rectangle in window-local
// coordinates. Defaults to (0, 0, 1280, 720) for a new window.
func (w *Window) ContentRect() graphics.Rect {
	if w == nil {
		return graphics.Rect{}
	}
	return w.rect
}

// textInputSource is what the adapter needs from a sink to drive the OS's text
// input: whether something is editing text, and where.
type textInputSource interface {
	TextInputArea() (bool, graphics.Rect)
}

// syncTextInput pushes the sink's text-input state to the OS when it changes.
//
// Without this nothing calls SDL_StartTextInput after window creation, so an
// on-screen keyboard never appears when a field is focused (MOBILE-PLAN.md P8).
// The area matters as much as the flag: SDL's Android backend sizes a hidden edit
// view from SDL_SetTextInputArea, and with a zero rect the InputMethodManager
// refuses to serve the IME at all.
func (w *Window) syncTextInput() {
	src, ok := w.sink.(textInputSource)
	if !ok {
		return
	}
	active, area := src.TextInputArea()
	// Keyboard flavour follows focus too: a password field must not
	// inherit the previous field's plain keyboard.
	var props platform.TextInputProps
	if active {
		if ps, ok := w.sink.(interface {
			TextInputProps() platform.TextInputProps
		}); ok {
			props = ps.TextInputProps()
		}
	}
	if envGet("MEUI_EVENT_DEBUG") != "" {
		eventDebug("syncTextInput active=%v area=%v props=%+v (cached active=%v)", active, area, props, w.textInputActive)
	}

	if active == w.textInputActive && area == w.textInputArea && props == w.textInputProps {
		return
	}
	w.textInputActive, w.textInputArea, w.textInputProps = active, area, props
	w.SetTextInputProps(props)
	w.SetTextInput(active, area)
}

// stampTouchProps copies the low-level window's latest touch/pen
// props (kind/pressure/tilt) onto a platform event under construction.
func (w *Window) stampTouchProps(ev *platform.Event) {
	if w.w == nil {
		return
	}
	kind, pressure, tiltX, tiltY := w.w.TouchProps()
	ev.Kind = platform.PointerKind(kind)
	ev.Pressure = pressure
	ev.TiltX = tiltX
	ev.TiltY = tiltY
}

// SetTextInputProps implements platform.TextInputPropsSetter: maps the
// platform keyboard request to SDL primitives and records it on the
// SDL window (applied at the next SetTextInput(true)).
func (w *Window) SetTextInputProps(props platform.TextInputProps) {
	if w == nil || w.w == nil {
		return
	}
	native := w.w.Native()
	native.SetTextInputProps(
		sdlTextInputTypeFor(props.Type),
		int32(props.Capitalization),
		props.Autocorrect,
		props.Multiline,
	)
}

// sdlTextInputTypeFor maps platform.TextInputType to SDL_TEXTINPUT_TYPE.
func sdlTextInputTypeFor(t platform.TextInputType) int32 {
	switch t {
	case platform.TextInputName:
		return 1
	case platform.TextInputEmail:
		return 2
	case platform.TextInputUsername:
		return 3
	case platform.TextInputPassword:
		return 4
	case platform.TextInputPasswordVisible:
		return 5
	case platform.TextInputNumber:
		return 6
	case platform.TextInputPIN:
		return 7
	case platform.TextInputPINVisible:
		return 8
	}
	// URL / Phone / Multiline have no dedicated SDL enum; plain text
	// plus the capitalization/autocorrect/multiline flags carry them.
	return 0
}

// SetTextInput implements platform.Window: it tells the OS whether to raise the
// on-screen keyboard, and where the text is being edited.
func (w *Window) SetTextInput(active bool, area graphics.Rect) {
	if w == nil || w.w == nil {
		return
	}
	// The sink reports logical coordinates; SDL's hidden edit view is sized in
	// physical pixels.
	if s := w.Scale(); s > 1 {
		area.X *= s
		area.Y *= s
		area.Width *= s
		area.Height *= s
	}
	// Native() is the mobilegles window, which owns the SDL handle.
	w.w.Native().SetTextInput(active, int32(area.X), int32(area.Y), int32(area.Width), int32(area.Height))
}

// SetContentRect resizes the window's content rectangle. The shim
// does not actually resize the OS surface (it stays at the
// initial 1280x720); the rect is recorded for the panel's layout
// pass.
func (w *Window) SetContentRect(r graphics.Rect) {
	if w != nil {
		w.rect = r
	}
}

// Resize asks the OS for a new window size. The size comes back through the pump as a
// resize event, so the drawable, the GL viewport and the toolkit's EventResize are all
// updated the way a user-dragged edge updates them. It reports false when the platform
// refused the request (no window, no SDL binding).
func (w *Window) Resize(width, height int32) bool {
	if w == nil || w.w == nil || width <= 0 || height <= 0 {
		return false
	}
	if s := w.Scale(); s > 1 {
		width = int32(float32(width) * s)
		height = int32(float32(height) * s)
	}
	return mobilegles.SetWindowSizeSDLWin(w.w.Native(), width, height)
}

// Content returns the content platform.Drawable previously passed to
// SetContent, or nil.
func (w *Window) Content() platform.Drawable {
	if w == nil {
		return nil
	}
	return w.content
}

// SetContent installs the content platform.Drawable (typically a
// meui.Panel). Stored until Show wires the draw callback.
func (w *Window) SetContent(c platform.Drawable) {
	if w == nil {
		return
	}
	w.content = c
	if w.w == nil {
		return
	}
	var painted func()
	if p, ok := c.(interface{ MarkPainted() }); ok {
		painted = p.MarkPainted
	}
	if p, ok := c.(interface{ NeedsPaint() bool }); ok {
		w.w.SetPaintState(p.NeedsPaint, painted)
	} else {
		w.w.SetPaintState(nil, painted)
	}
}

// SetPaintState lets meui.App supply the idle-frame gate from the enclosing
// toolkit window (the content is normally a Panel, not the window itself).
func (w *Window) SetPaintState(needs func() bool, painted func()) {
	if w != nil && w.w != nil {
		w.w.SetPaintState(needs, painted)
	}
}

// ValidateLayout triggers a layout pass on the content. Stub in the
// shim: meui panels manage their own layout on graphics.Paint.
func (w *Window) ValidateLayout() {}

// CaptureAfterFrame arms framebuffer capture for the render-parity
// harness: after n rendered frames the framebuffer is read and cb fires
// with 0xAARRGGBB pixels (bottom-up), then the window closes.
func (w *Window) CaptureAfterFrame(n int, cb func(pixels []uint32, w, h int32)) {
	if w == nil || w.w == nil {
		return
	}
	w.w.CaptureAfterFrame = n
	w.w.OnCapture = cb
}

// PushEvent queues a platform event into the window's event queue so
// it dispatches on the render thread — the same path live SDL events
// take. Used by scripted tests to inject deterministic input.
func (w *Window) PushEvent(ev platform.Event) {
	if w == nil || w.w == nil {
		return
	}
	e := ev
	w.w.PushEvent(toNativeEvent(&e))
}

// CaptureNext arms a one-shot framebuffer capture on the next rendered
// frame. The window stays open — cb fires from the render thread with
// 0xAARRGGBB pixels (bottom-up). Arm repeatedly for screenshot
// sequences.
func (w *Window) CaptureNext(cb func(pixels []uint32, w, h int32)) {
	if w == nil || w.w == nil {
		return
	}
	w.w.CaptureNext = true
	w.w.OnCaptureNext = cb
}

// SetCursor applies a system cursor by logical name.
//
// Every cursor the window shows goes through here — the content hover, the
// resize edges and the title bar — so MEUI_CURSOR_DEBUG (=1 changes, =2 every
// call) logs the whole story, with the pointer position that caused it.
func (w *Window) SetCursor(name string) {
	if dbg := os.Getenv("MEUI_CURSOR_DEBUG"); dbg != "" &&
		(dbg == "2" || name != w.lastCursorLogged) {
		w.lastCursorLogged = name
		log.Printf("[cursor] (%.0f,%.0f) -> %q", w.lastMouseX, w.lastMouseY, name)
	}
	if w != nil && w.w != nil {
		w.w.SetCursor(name)
	}
}

// SetSink installs the input-event receiver (the meui window). Input
// hooks bound in Show route every platform event through
// sink.HandleEvent. Without a sink, input is ignored (render-only mode).
func (w *Window) SetSink(s platform.Sink) {
	if w != nil {
		w.sink = s
	}
}

// Show installs the draw callback and arms the window for display.
// The window becomes visible when Start runs. Calling Show more
// than once is a no-op.
//
// The draw callback prefers a DrawCallback field on the content
// (the meui.Panel idiom — set to a function that draws the full
// window tree) and falls back to graphics.Paint. Reflection is used to
// read the func field because the shim cannot import the meui
// package (cycle: meui imports meuishim).
func (w *Window) Show() {
	if w == nil || w.w == nil {
		return
	}
	w.w.OnDraw = func(canvas *mobilegles.Canvas, wpx, hpx int32) {
		if w.content == nil {
			// No content installed: still draw the title-bar chrome so
			// the window is draggable/closable and visibly correct.
			if w.titleBar != nil && w.titleBarVisible {
				w.titleBar.PaintBar(wrapCanvas(canvas), float32(wpx))
			}
			return
		}
		// Render size: same single source of truth as RunFrame
		// (EffectiveSize) — layout/paint MUST use the identical value
		// the viewport was cleared with or content jitters mid-drag.
		mobilegles.SizeProbe(w.w.Native())
		if ew, eh := mobilegles.EffectiveSize(w.w.Native()); ew > 0 && eh > 0 {
			wpx, hpx = ew, eh
		}
		// Projection sync EVERY frame: SetScreenSize normally arrives
		// via the platform.EventResize handler, but that event can race the
		// async Wayland configure — when missed, the projection keeps
		// the OLD screen size and content clips at the pre-resize
		// bounds (the maximize-clip bug). Idempotent and cheap.
		if envGet("MEUI_RASTER_THREAD") != "1" {
			mobilegles.SetScreenSize(float32(wpx), float32(hpx))
		}
		wrap := wrapCanvas(canvas)
		// Raster-record prototype (FRAME-3): when MEUI_RASTER_RECORD=1,
		// painting goes into a RecordingDevice over a null sink and the
		// op log is replayed onto the real device at frame end (below).
		// Same-thread execution for now; the record/replay seam is the
		// production shape for a raster thread. Default off.
		var recorder *graphics.RecordingDevice
		rasterThread := envGet("MEUI_RASTER_THREAD") == "1"
		if envGet("MEUI_RASTER_RECORD") == "1" || rasterThread {
			recorder = graphics.NewRecordingDevice(graphics.NewTestDevice(float32(wpx), float32(hpx)))
			wrap = graphics.NewCanvas(recorder)
		}
		defer func() {
			if recorder == nil {
				return
			}
			t0 := time.Now()
			if rasterThread {
				// FRAME-3: hand the op log to the raster goroutine,
				// which MakeCurrents this window's context, replays,
				// flushes and swaps on its own thread. One frame in
				// flight (back-pressure): we wait here, so the UI
				// thread never touches GL while the context is
				// current on the raster thread.
				w.startRasterThread()
				done := make(chan struct{})
				// Back-pressure: at most 2 frames in flight (one
				// replaying on the raster goroutine + this one
				// queued). Waiting for the oldest bounds latency
				// to ~1 frame while UI recording overlaps replay.
				w.rasterMu.Lock()
				for len(w.rasterPending) >= 2 {
					oldest := w.rasterPending[0]
					w.rasterPending = w.rasterPending[1:]
					w.rasterMu.Unlock()
					<-oldest
					w.rasterMu.Lock()
				}
				w.rasterPending = append(w.rasterPending, done)
				w.rasterMu.Unlock()
				w.rasterJobs <- rasterJob{rec: recorder, dst: wrapCanvas(canvas).Device(), done: done, bg: w.w.Background, w: int32(wpx), h: int32(hpx)}
				eventDebug("raster-thread ops=%d handoff=%v", len(recorder.Ops), time.Since(t0))
			} else {
				recorder.Replay(wrapCanvas(canvas).Device())
				if envGet("MEUI_RASTER_RECORD") != "" {
					eventDebug("raster-replay ops=%d replay=%v", len(recorder.Ops), time.Since(t0))
				}
			}
		}()
		// Canvas-state trace: the content is bracketed by Save/Translate/Restore
		// and a clip reset, and a save or translate that is not balanced across a
		// frame would offset content by a growing amount - cleared only when the
		// canvas is recreated on a size change, which is exactly the reported
		// vertical-resize corruption. Logging entry and exit depth with the matrix
		// makes any drift visible.
		if os.Getenv("MEUI_CANVAS_TRACE") != "" {
			entryClip := wrap.ClipDepth()
			defer func() {
				log.Printf("[canvas] clip-depth %d -> %d", entryClip, wrap.ClipDepth())
			}()
		}
		rect := graphics.NewRect(0, 0, float32(wpx), float32(hpx))
		if w.windowRadius > 0 && w.w != nil {
			// Rounded window plate: the transparent framebuffer lets the
			// desktop show through the corners (see SetWindowRounded).
			plate := graphics.NewPaint()
			plate.SetColor(graphics.Color(w.w.Background))
			if w.windowTopOnly {
				// GNOME headerbar style: round the top corners only —
				// an over-tall rounded plate clipped to the window
				// leaves the bottom corners square.
				canvas.Save()
				canvas.ClipRect(mobilegles.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height})
				tall := graphics.NewRect(rect.X, rect.Y, rect.Width, rect.Height+w.windowRadius)
				wrap.DrawRoundedRect(tall, w.windowRadius, w.windowRadius, plate)
				canvas.Restore()
			} else {
				wrap.DrawRoundedRect(rect, w.windowRadius, w.windowRadius, plate)
			}
			if wr, ok := w.titleBar.(interface{ SetWindowRadius(float32) }); ok {
				wr.SetWindowRadius(w.windowRadius)
			}
			// The frame's outline follows the same plate shape.
			if wt, ok := w.titleBar.(interface{ SetWindowTopOnly(bool) }); ok {
				wt.SetWindowTopOnly(w.windowTopOnly)
			}
		}
		// Safe-area insets, computed once per frame and reported on change. The
		// content tree stays 0-based and this is the one place that converts to
		// window space — deliver does the inverse for pointer events.
		ins := w.safeInsets(wpx, hpx)
		w.deliverInsets(ins)
		if w.titleBar != nil && w.titleBarVisible {
			// The content tree stays fully 0-based in a window minus
			// bar space. Drawing translates DOWN by the bar; mouse
			// events translate UP (see deliver) — one consistent
			// transform at each boundary.
			bar := w.titleBar.BarHeight()
			rect = graphics.NewRect(0, 0,
				float32(wpx)-ins.Left-ins.Right, float32(hpx)-bar-ins.Top-ins.Bottom)
			layoutRan := false
			sizeChanged := false
			if rw, rh := w.lastContentSize(); rw != int32(rect.Width) || rh != int32(rect.Height) {
				w.storeContentSize(int32(rect.Width), int32(rect.Height))
				if nl, ok := w.content.(interface{ SetNeedsLayout() }); ok {
					nl.SetNeedsLayout()
				}
				layoutRan = true
				sizeChanged = true
			}
			// MEUI_LAYOUT_TRACE: the window is wpx x hpx, the bar is `bar`, and the
			// content is laid out for (wpx) x (hpx-bar) and then drawn translated
			// down by `bar`. If a resize changes wpx/hpx without this branch taking
			// the layout decision, the tree keeps geometry for the old height and is
			// drawn at the new one - an offset of exactly the resize delta, cleared
			// only when something else later forces a layout, which is why the
			// owner sees it intermittently.
			if os.Getenv("MEUI_LAYOUT_TRACE") != "" {
				log.Printf("[layout] window=%dx%d bar=%.0f content=%dx%d layout=%v",
					wpx, hpx, bar, int32(rect.Width), int32(rect.Height), layoutRan)
			}
			// Force exactly ONE follow-up frame after a content-size change.
			// Doing this unconditionally marked the whole tree dirty on every
			// frame, so the idle paint gate never engaged and a static demo
			// pinned a CPU core. Layouts requested by widgets are still
			// validated by Window.Paint itself.
			if sizeChanged {
				if mr, ok := w.content.(interface{ MarkForRedraw() }); ok {
					mr.MarkForRedraw()
				}
				if vl, ok := w.content.(interface{ ValidateLayout() }); ok {
					vl.ValidateLayout()
				}
			}
			// Transform on wrap (not canvas): in record mode wrap is
			// backed by the RecordingDevice, and the transform must
			// enter the op stream or replay lands at design scale.
			// In direct mode wrap forwards to the same device, so
			// this is identical to transforming canvas directly.
			wrap.Save()
			wrap.Translate(ins.Left, bar+ins.Top)
			if cb := lookupDrawCallback(w.content); cb != nil {
				cb(wrap, rect)
			} else {
				w.content.Paint(wrap, rect)
			}
			wrap.Restore()
			// Re-validate AFTER the content's paint. The content's frame rects are
			// only updated by its own Paint, so the ValidateLayout above ran against
			// the PREVIOUS frame's rects - and then cleared needsLayout, so the new
			// size never laid out: the tree stayed one size behind, permanently,
			// until something else forced a layout. On a fast drag or a maximise
			// that "previous size" is the whole resize delta away, which is the
			// reported corruption.
			if layoutRan {
				if nl, ok := w.content.(interface{ SetNeedsLayout() }); ok {
					nl.SetNeedsLayout()
				}
				if vl, ok := w.content.(interface{ ValidateLayout() }); ok {
					vl.ValidateLayout()
				}
				if mr, ok := w.content.(interface{ MarkForRedraw() }); ok {
					mr.MarkForRedraw()
				}
			}
			// The bar draws OUTSIDE the content tree: drop any clip the
			// content left active, or bar text/primitives get stamped
			// with a stale content rect and shader-discarded.
			wrap.ResetClip()
			w.titleBar.PaintBar(wrap, float32(wpx))
			// Window-space overlays (dropdowns, popups) paint LAST so
			// they cover the chrome — a title-bar combo's dropdown
			// must overlay the bar, not hide beneath it.
			if po, ok := w.titleBar.(interface {
				PaintOverlay(*graphics.Canvas, float32, float32, float32)
			}); ok {
				// The frame gets the whole window (chrome included) so its
				// outline encloses the title bar too.
				po.PaintOverlay(wrap, bar, float32(wpx), float32(hpx))
			}
			w.pumpReplay()
			if !rasterThread {
				w.eraseRoundedCorners(canvas)
			}
			return
		}
		// No chrome (mobile fullscreen): logical coords are the physical
		// surface divided by the density; Scale() maps them back exactly once.
		// The content still stays out of the safe area, and the same 0-based
		// rule applies.
		scale := w.Scale()
		lw := float32(wpx) / scale
		lh := float32(hpx) / scale
		rect = graphics.NewRect(0, 0, lw, lh)
		if ins.Left != 0 || ins.Top != 0 || ins.Right != 0 || ins.Bottom != 0 {
			rect = graphics.NewRect(0, 0,
				lw-ins.Left-ins.Right, lh-ins.Top-ins.Bottom)
		}
		// Transform on wrap for the same reason as the chrome branch:
		// the density scale must be recorded or replayed frames land
		// at design size (Android record-mode squeeze).
		wrap.Save()
		wrap.Scale(scale, scale)
		wrap.Translate(ins.Left, ins.Top)
		if cb := lookupDrawCallback(w.content); cb != nil {
			cb(wrap, rect)
		} else {
			w.content.Paint(wrap, rect)
		}
		wrap.Restore()
		w.pumpReplay()
		if !rasterThread {
			w.eraseRoundedCorners(canvas)
		}
	}
	w.bindInput()

	// Raise the window to the front after initial setup so it's
	// visible and doesn't get buried under other applications.
	w.w.Native().Raise()
}

// rasterJob is one recorded frame handed to the raster goroutine.
type rasterJob struct {
	rec  *graphics.RecordingDevice
	dst  graphics.Device
	done chan struct{}
	bg   mobilegles.Color
	w, h int32
}

// startRasterThread launches the FRAME-3 raster goroutine (once). It
// locks itself to one OS thread for its lifetime, then per job:
// MakeCurrent this window's context, replay the op log, flush
// batches and swap. The UI thread blocks on done, so GL calls are
// never concurrent; binding caches are invalidated after every
// context switch (they are process-global, contexts are not).
func (w *Window) startRasterThread() {
	w.rasterOnce.Do(func() {
		// Create the shared second context HERE (UI thread, ctx1
		// current — SDL shares with the calling thread's context).
		// The raster goroutine then binds its own context and never
		// steals ctx1: no unbind/bind ping-pong between threads.
		if w.w.PrepareSharedContext() {
			// VAOs are per-context (not shareable): the baked SDF
			// VAO is invalid in ctx2, so the raster thread uses the
			// legacy per-flush attrib setup there.
			mobilegles.SetSDFVAOEnabled(false)
		}
		w.w.RasterThreadMode = true
		w.w.PresentedByRaster = true
		w.w.RasterDrain = w.drainRaster
		w.rasterJobs = make(chan rasterJob, 2)
		go func() {
			runtime.LockOSThread()
			for job := range w.rasterJobs {
				if w.w.MakeSharedCurrent() {
					mobilegles.InvalidateGLStateCache()
					mobilegles.ResetClipState()
					// MakeCurrent/ApplyBaseContextState leaves the
					// viewport at the probed logical size; the frame
					// was recorded against the physical drawable.
					// Re-assert screen size + viewport (and re-clear:
					// the UI thread's clear is not in the op log).
					mobilegles.SetScreenSize(float32(job.w), float32(job.h))
					job.dst.ClearWithViewport(uint32(job.bg), 0, 0, job.w, job.h)
					job.rec.Replay(job.dst)
					mobilegles.FlushBatches()
					w.w.Swap()
				} else {
					eventDebug("raster-thread: MakeCurrent failed, frame dropped")
				}
				close(job.done)
			}
		}()
	})
}

// drainRaster blocks until every handed-off frame has been
// replayed+swapped by the raster goroutine (used before a resize
// bind on the UI thread).
func (w *Window) drainRaster() {
	for {
		w.rasterMu.Lock()
		if len(w.rasterPending) == 0 {
			w.rasterMu.Unlock()
			return
		}
		oldest := w.rasterPending[0]
		w.rasterPending = w.rasterPending[1:]
		w.rasterMu.Unlock()
		<-oldest
	}
}

// eraseRoundedCorners zeroes the framebuffer alpha outside the window
// plate so the compositor shows the desktop through the corners. Runs
// after all frame content so nothing repaints over the cleared region.
func (w *Window) eraseRoundedCorners(canvas *mobilegles.Canvas) {
	if w == nil || w.w == nil || w.windowRadius <= 0 {
		return
	}
	ew, eh := mobilegles.EffectiveSize(w.w.Native())
	if ew <= 0 || eh <= 0 {
		return
	}
	mobilegles.EraseRoundedCorners(0, 0, float32(ew), float32(eh), w.windowRadius, w.windowTopOnly)
}

// lookupDrawCallback returns the value of a `DrawCallback` field on
// the given value, if it exists and is a func(canvas *graphics.Canvas, rect graphics.Rect).
// Returns nil if the field is missing, the wrong type, or nil.
func lookupDrawCallback(v platform.Drawable) func(*graphics.Canvas, graphics.Rect) {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return nil
	}
	f := rv.Elem().FieldByName("DrawCallback")
	if !f.IsValid() || f.Kind() != reflect.Func || f.IsNil() {
		return nil
	}
	ft := f.Type()
	if ft.NumIn() != 2 || ft.NumOut() != 0 {
		return nil
	}
	canvasArg := ft.In(0)
	rectArg := ft.In(1)
	wantCanvas := reflect.TypeOf((*graphics.Canvas)(nil))
	wantRect := reflect.TypeOf(graphics.Rect{})
	if canvasArg != wantCanvas || rectArg != wantRect {
		return nil
	}
	return func(c *graphics.Canvas, r graphics.Rect) {
		f.Call([]reflect.Value{reflect.ValueOf(c), reflect.ValueOf(r)})
	}
}

// HaltEventLoop is a no-op kept for API parity with potential
// future meui.Window.Close handling. The shim's OS window is
// closed by pressing the X button or the user closing the window.
func (w *Window) Close() {
	if w == nil || w.w == nil {
		return
	}
	w.w.Close()
}

// Shutdown tears down the platform layer (SDL). Windowed test harnesses
// call it after the last window closes so the process exits cleanly.
func Shutdown() {
	mobilegles.Shutdown()
}

// AttachConsole is a no-op stub matching the unison API (Windows
// GUI app console attachment). mobilegles has no console subsystem.
func AttachConsole() {}

// StartupFinishedCallback is a func alias matching the unison
// callback type used as the argument to Start.
type StartupFinishedCallback func()

// Start runs the application event loop. The callback (if non-nil)
// is invoked synchronously first, so that any window/content
// setup it performs is in place before Run begins. Run then
// blocks on the most recently created Window until the user
// closes the window. Returns when the OS window closes.
func Start(callback StartupFinishedCallback) {
	if callback != nil {
		callback()
	}
	first := primary()
	if first == nil || first.w == nil {
		return
	}
	defer platform.CloseRecorder()

	// This goroutine IS the UI thread. Record it so platform.InvokeTask can
	// run inline for callers already here, and drain queued cross-thread work
	// at the start of every frame.
	platform.EnterUIThread()

	// The SDL pump runs INLINE in the pump-owner window's RunFrame
	// (same thread as GL — concurrent SDL_PollEvent + GL on separate
	// threads can deadlock the X connection). Multi-window: the owner
	// pumps once per frame and events route to per-window queues by
	// windowID (mobilegles.PumpAll → pumpSDL3Routed).

	// Window 1's loop runs inline on the MAIN goroutine: its GL context
	// was made current here at creation and must never move threads.
	// The app exits when the LAST window closes: after window 1 closes,
	// this loop keeps the SDL pump alive on this thread so secondary
	// windows (which run their own frame loops) keep receiving events.
	var frames int
	last := time.Now()
	pacer := newFramePacerFromEnv()
	for {
		loopStart := time.Now()
		// Queued cross-thread work runs here, on the UI thread, before
		// layout and paint — so widget mutations never race a frame.
		platform.DrainTasks()
		dropClosedWindows()
		wins := liveWindows()
		if len(wins) == 0 {
			break
		}
		// Paint EVERY open window from this thread — the UI thread. The toolkit
		// is single-threaded by contract (widget mutation and painting are
		// serialized here, which is why DrainTasks runs on this thread before
		// layout and paint), so giving each window its own paint thread races
		// stream callbacks against the trees they mutate. RunFrame re-asserts
		// that window's context and invalidates the renderer's binding caches,
		// and the renderer lock serializes the frames themselves.
		//
		// Driving only currentWindow() left every other window with no frame at
		// all: it never painted and never took input.
		if first.w.IsClosed() {
			// The pump owner is gone but other windows remain: keep the global
			// SDL pump alive on this thread so they keep receiving events.
			first.w.RunFrameTasks()
			time.Sleep(5 * time.Millisecond)
		}
		for _, w := range wins {
			if w.w == nil {
				continue
			}
			if w.w.IsClosed() {
				// Close only FLAGS the window; Destroy releases the OS surface
				// and GL context. Skipping closed windows here (the old
				// behaviour) left the OS window on screen forever - no longer
				// framed, no longer receiving routed events, and with no
				// hit-test handler, so it could not be dragged or closed. That
				// is the "when I close a window it does not close, it just
				// freezes, cannot even drag it" report, and the same zombie
				// explains windows stuck showing stale content.
				w.w.Destroy()
				dropWindow(w)
				continue
			}
			budget := stallBudget()
			if budget <= 0 {
				w.w.RunFrame(&frames, &last)
				continue
			}
			started := time.Now()
			w.w.RunFrame(&frames, &last)
			if spent := time.Since(started); spent >= budget {
				reportStall(w, spent, budget)
			}
		}
		pacer.Wait(loopStart)
	}
}

// spawnWindowLoop runs a window's render loop on a fresh locked
// goroutine — the thread that CREATED the window's context. The
// context is made current there at creation and never moves.
func spawnWindowLoop(w *Window) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var frames int
		last := time.Now()
		pacer := newFramePacerFromEnv()
		for !w.w.IsClosed() {
			start := time.Now()
			w.w.RunFrame(&frames, &last)
			pacer.Wait(start)
		}
		dropWindow(w)
	}()
}

// bindInput wires the platform (SDL) input hooks to the sink. Mouse-move
// while a button is held is synthesized as mouseDrag (the internal window
// layer has no button state on move). Escape closes the window. With
// MEUI_REPLAY_EVENTS set, a recorded event stream is ALSO pumped through
// the same hooks (one event per rendered frame) for scripted tests.
func (w *Window) bindInput() {
	if os.Getenv("MEUI_LAYOUT_DEBUG") != "" {
		fmt.Printf("[bindInput] w=%p sink=%v\n", w.w, w.sink != nil)
	}
	if w.sink == nil {
		return
	}
	// Touch taps never reach deliver() below: the low-level window
	// synthesizes mouse events from touches and calls the OnMouse*
	// callbacks directly. Without this hook the soft keyboard never
	// syncs on Android (focus changes, keyboard doesn't).
	if w.w != nil {
		w.w.OnSyntheticMouse = w.syncTextInput
		// Damage hook (opt-in partial repaint, RENDER-4): the sink's
		// logical damage rect scaled to physical pixels.
		w.w.DamageRectFn = func() (int32, int32, int32, int32, bool) {
			src, ok := w.sink.(interface {
				DamageRect() (graphics.Rect, bool)
			})
			if !ok {
				return 0, 0, 0, 0, false
			}
			r, ok := src.DamageRect()
			if !ok || r.Width <= 0 || r.Height <= 0 {
				return 0, 0, 0, 0, false
			}
			// Design space -> window space (fit transform + content
			// origin), then the shim's own inset translate, then scale.
			if ct, ok := w.sink.(interface {
				ContentToWindow(graphics.Rect) graphics.Rect
			}); ok {
				r = ct.ContentToWindow(r)
			}
			r.X += w.insets.Left
			r.Y += w.insets.Top
			s := w.Scale()
			if s == 0 {
				s = 1
			}
			return int32(r.X * s), int32(r.Y * s), int32(r.Width * s), int32(r.Height * s), true
		}
	}
	deliver := func(ev *platform.Event) bool {
		if ev.When.IsZero() {
			ev.When = time.Now()
		}
		// Physical pointer coordinates become logical content coordinates
		// before the bar/inset shifts.
		if scale := w.Scale(); scale > 1 {
			switch ev.Type {
			case platform.EventMouseDown, platform.EventMouseUp, platform.EventMouseMove, platform.EventMouseDrag, platform.EventMouseWheel:
				ev.Pos.X /= scale
				ev.Pos.Y /= scale
				if ev.Type == platform.EventMouseWheel {
					ev.DeltaX /= scale
					ev.DeltaY /= scale
				}
			}
		}
		// The content tree is 0-based below the title bar — window
		// mouse coordinates shift UP by the bar height.
		if w.titleBar != nil && w.titleBarVisible {
			bar := w.titleBar.BarHeight()
			switch ev.Type {
			case platform.EventMouseDown, platform.EventMouseUp, platform.EventMouseMove, platform.EventMouseDrag, platform.EventMouseWheel:
				ev.Pos.Y -= bar
			}
		}
		// Safe-area insets shift the content the same way the bar does, and the
		// same rule applies: the content tree is 0-based, and this is the only
		// place that converts. Forgetting it here would leave every hit target
		// offset by the inset while the paint looked right.
		if w.insets.Left != 0 || w.insets.Top != 0 {
			switch ev.Type {
			case platform.EventMouseDown, platform.EventMouseUp, platform.EventMouseMove, platform.EventMouseDrag, platform.EventMouseWheel:
				ev.Pos.X -= w.insets.Left
				ev.Pos.Y -= w.insets.Top
			}
		}
		if platform.EventRecorderEnabled() {
			platform.RecordEvent(ev)
		}
		handled := w.sink.HandleEvent(ev)
		// Focus may have moved, and with it whether the keyboard should be up.
		w.syncTextInput()
		return handled
	}

	w.w.OnMouseDown = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		if os.Getenv("MEUI_LAYOUT_DEBUG") != "" {
			fmt.Printf("[hook] mouseDown at (%.0f,%.0f) button=%d\n", p.X, p.Y, button)
		}
		if w.titleBar != nil && w.titleBarVisible && toUnisonButton(button) == 0 {
			if edge := mobilegles.EdgeZone(p.X, p.Y, float32(w.w.Width()), float32(w.w.Height())); edge != 0 {
				w.resizeEdge = edge
				w.resizeStartX, w.resizeStartY = p.X, p.Y
				w.resizeStartW, w.resizeStartH = w.w.Width(), w.w.Height()
				w.resizeStartPX, w.resizeStartPY = mobilegles.WindowPos(w.w.Native())
				w.resizeStartGX, w.resizeStartGY = mobilegles.GlobalMousePos()
				w.resizeLastPX, w.resizeLastPY = w.resizeStartPX, w.resizeStartPY
				w.resizeLastW, w.resizeLastH = w.resizeStartW, w.resizeStartH
				return true
			}
		}
		if tb := w.titleBar; tb != nil && w.titleBarVisible && p.Y <= tb.BarHeight() {
			eventDebug("barDown pos=(%v,%v) rawBtn=%v clicks=%v edge=%d",
				p.X, p.Y, button, clickCount, mobilegles.EdgeZone(p.X, p.Y, float32(w.w.Width()), float32(w.w.Height())))
			// Desktop convention: double-click on the plain bar
			// toggles maximize/restore (buttons/middle widgets fall
			// through via the false return; resize edges never reach
			// the bar path). clicks==2 only — triple+ clicks must not
			// toggle twice.
			if clickCount == 2 && toUnisonButton(button) == 0 && tb.BarDoubleClick(p.X, p.Y) {
				eventDebug("barDown -> BarDoubleClick CONSUMED (toggle)")
				return true
			}
			consumed := tb.BarMouseDown(p.X, p.Y, toUnisonButton(button))
			// Plain-bar press starts a manual move on backends where the
			// app receives every press and SetWindowPosition is honored
			// (X11). On Wayland the bar is DRAGGABLE so this never runs —
			// the WM moves the window and swallows the press. Never drag
			// a maximized window; restore runs through the toggle.
			// Snapshot in SCREEN space: window-relative motion events feed
			// back on themselves once the window starts moving underneath
			// the cursor (jitter), while the desktop-relative cursor does
			// not move with the window.
			if !consumed && toUnisonButton(button) == 0 && !mobilegles.WindowMaximized(w.w.Native()) {
				w.barDrag = true
				w.barDragMX, w.barDragMY = mobilegles.GlobalMousePos()
				w.barDragPX, w.barDragPY = mobilegles.WindowPos(w.w.Native())
				w.SetCursor("move")
				eventDebug("barDrag START mouse=(%v,%v) winPos=(%d,%d)", w.barDragMX, w.barDragMY, w.barDragPX, w.barDragPY)
			}
			return consumed
		}
		b := toUnisonButton(button)
		if b >= 0 && b < 32 {
			w.pressedButtons |= 1 << uint(b)
		}
		ev := &platform.Event{Type: platform.EventMouseDown, Pos: graphics.Point{X: p.X, Y: p.Y}, Button: b, ClickCount: clickCount, Mods: platform.Modifiers(mod)}
		w.stampTouchProps(ev)
		return deliver(ev)
	}
	w.w.OnMouseUp = func(p mobilegles.Point, button, clickCount int, mod mobilegles.KeyMod) bool {
		if w.barDrag {
			w.barDrag = false
			w.SetCursor("")
			eventDebug("barDrag END at (%v,%v)", p.X, p.Y)
			return true
		}
		if w.resizeEdge != 0 {
			w.resizeEdge = 0
			// Release exits resize mode: re-evaluate the cursor at the
			// release point — resize cursor only while still on an
			// edge strip, otherwise back to the arrow.
			if edge := mobilegles.EdgeZone(p.X, p.Y, float32(w.w.Width()), float32(w.w.Height())); edge != 0 {
				w.SetCursor(edgeCursorName(edge))
			} else {
				w.SetCursor("")
			}
			return true
		}
		if tb := w.titleBar; tb != nil && w.titleBarVisible && p.Y <= tb.BarHeight() {
			return tb.BarMouseUp(p.X, p.Y, toUnisonButton(button))
		}
		b := toUnisonButton(button)
		if b >= 0 && b < 32 {
			w.pressedButtons &^= 1 << uint(b)
		}
		ev := &platform.Event{Type: platform.EventMouseUp, Pos: graphics.Point{X: p.X, Y: p.Y}, Button: b, ClickCount: clickCount, Mods: platform.Modifiers(mod)}
		w.stampTouchProps(ev)
		return deliver(ev)
	}
	w.w.OnMouseMove = func(p mobilegles.Point, mod mobilegles.KeyMod) bool {
		w.lastMouseX, w.lastMouseY = p.X, p.Y
		if w.barDrag {
			// Screen-space delta from the drag-start snapshot: immune
			// to the window moving underneath the cursor mid-drag.
			gx, gy := mobilegles.GlobalMousePos()
			px := w.barDragPX + int32(gx-w.barDragMX)
			py := w.barDragPY + int32(gy-w.barDragMY)
			ax, ay := mobilegles.WindowPos(w.w.Native())
			eventDebug("barDrag move gmouse=(%.0f,%.0f) want=(%d,%d) actual=(%d,%d)", gx, gy, px, py, ax, ay)
			mobilegles.MoveSDLWinBy(w.w.Native(), px, py)
			return true
		}
		if w.resizeEdge != 0 {
			// Screen-space delta from the press snapshot: window-
			// relative coords feed back on themselves once a
			// left/top resize starts moving the origin (jitter).
			gx, gy := mobilegles.GlobalMousePos()
			dx := gx - w.resizeStartGX
			dy := gy - w.resizeStartGY
			nw, nh := w.resizeStartW, w.resizeStartH
			if w.resizeEdge&mobilegles.EdgeRight != 0 {
				nw += int32(dx)
			}
			if w.resizeEdge&mobilegles.EdgeLeft != 0 {
				nw -= int32(dx)
			}
			if w.resizeEdge&mobilegles.EdgeBot != 0 {
				nh += int32(dy)
			}
			if w.resizeEdge&mobilegles.EdgeTop != 0 {
				nh -= int32(dy)
			}
			if nw < 200 {
				nw = 200
			}
			if nh < 150 {
				nh = 150
			}
			// Left/top resize moves the top-left corner so the grabbed
			// edge follows the mouse. Derive the origin shift from the
			// CLAMPED size delta, not the raw mouse delta — otherwise
			// the edge detaches from the cursor at minimum size.
			px, py := w.resizeStartPX, w.resizeStartPY
			if w.resizeEdge&mobilegles.EdgeLeft != 0 {
				px += w.resizeStartW - nw
			}
			if w.resizeEdge&mobilegles.EdgeTop != 0 {
				py += w.resizeStartH - nh
			}
			// Change-gated: re-sending identical configures fights
			// KWin's in-flight configure and reads back as flicker.
			// Origin+size go out as ONE atomic X11 request when both
			// change — split requests can land in different KWin
			// frames (1-frame tear, the left/top flicker).
			moved := px != w.resizeLastPX || py != w.resizeLastPY
			sized := nw != w.resizeLastW || nh != w.resizeLastH
			if moved && sized {
				if !mobilegles.MoveResizeSDLWin(w.w.Native(), px, py, nw, nh) {
					mobilegles.MoveSDLWinBy(w.w.Native(), px, py)
					mobilegles.ResizeWindow(w.w.Native(), nw, nh)
				}
				eventDebug("resize send pos=(%d,%d) size=(%d,%d)", px, py, nw, nh)
				w.resizeLastPX, w.resizeLastPY = px, py
				w.resizeLastW, w.resizeLastH = nw, nh
			} else {
				if moved {
					mobilegles.MoveSDLWinBy(w.w.Native(), px, py)
					w.resizeLastPX, w.resizeLastPY = px, py
				}
				if sized {
					mobilegles.ResizeWindow(w.w.Native(), nw, nh)
					w.resizeLastW, w.resizeLastH = nw, nh
				}
			}
			return true
		}
		if w.titleBar != nil && w.titleBarVisible {
			if edge := mobilegles.EdgeZone(p.X, p.Y, float32(w.w.Width()), float32(w.w.Height())); edge != 0 {
				w.SetCursor(edgeCursorName(edge))
				return true // keep the resize cursor — the sink would override
			}
		}
		if tb := w.titleBar; tb != nil && w.titleBarVisible && p.Y <= tb.BarHeight() {
			tb.BarMouseMove(p.X, p.Y)
			// Bar interior is arrow territory — reset the cursor here,
			// otherwise a resize cursor picked up on the top edge strip
			// sticks until the pointer leaves the bar entirely.
			w.SetCursor("")
			return true
		}
		et := platform.EventMouseMove
		button := 0
		if w.pressedButtons != 0 {
			et = platform.EventMouseDrag
			button = 0 // primary held button
			for b := 0; b < 32; b++ {
				if w.pressedButtons&(1<<uint(b)) != 0 {
					button = b
					break
				}
			}
		}
		ev := &platform.Event{Type: et, Pos: graphics.Point{X: p.X, Y: p.Y}, Button: button, Mods: platform.Modifiers(mod)}
		w.stampTouchProps(ev)
		consumed := deliver(ev)
		// Hover cursor: only meaningful when no button is held.
		//
		// Query the *delivered* point: deliver() shifts mouse events up by the
		// title-bar height so widget coordinates are content-based, and the
		// cursor walk must use the same space. Querying the raw window point
		// here put every cursor zone a title bar lower than the widgets it
		// belonged to — the edit cursor reached up over the buttons above the
		// editor and dropped out before the pane's bottom.
		if et == platform.EventMouseMove {
			if cs, ok := w.sink.(platform.CursorSource); ok {
				name := ""
				if cur := cs.CursorAt(ev.Pos.X, ev.Pos.Y); cur != nil {
					name = cur.Name()
				}
				// MEUI_CURSOR_DEBUG=1: log every cursor *change* with the
				// point that produced it (cursor auditing without a
				// screenshot: drive the pointer and read the log).
				w.SetCursor(name)
			}
		}
		return consumed
	}
	w.w.OnMouseWheel = func(p mobilegles.Point, delta mobilegles.Point, mod mobilegles.KeyMod) bool {
		if tb := w.titleBar; tb != nil && w.titleBarVisible && p.Y <= tb.BarHeight() {
			if mw, ok := any(tb).(interface {
				OnMouseWheel(float32, float32, float32, float32) bool
			}); ok {
				return mw.OnMouseWheel(p.X, p.Y, delta.X, delta.Y)
			}
		}
		return deliver(&platform.Event{Type: platform.EventMouseWheel, Pos: graphics.Point{X: p.X, Y: p.Y}, DeltaX: delta.X, DeltaY: delta.Y, Mods: platform.Modifiers(mod)})
	}
	w.w.OnKeyDown = func(key mobilegles.Keycode, mod mobilegles.KeyMod, repeat bool) bool {
		return w.dispatchKeyDown(key, mod, repeat, deliver)
	}
	// The OS back gesture: offer it to the app, and close only when nothing took it.
	// Returning false here is what makes the window close at the root of the stack.
	w.w.OnBack = func() bool {
		return deliver(&platform.Event{Type: platform.EventBack})
	}
	w.w.OnTouchCancel = func() bool {
		return deliver(&platform.Event{Type: platform.EventTouchCancel})
	}
	w.w.OnKeyUp = func(key mobilegles.Keycode, mod mobilegles.KeyMod, repeat bool) bool {
		return deliver(&platform.Event{Type: platform.EventKeyUp, Key: platform.KeyCode(key), Mods: platform.Modifiers(mod), Repeat: repeat})
	}
	w.w.OnRuneTyped = func(ch rune) bool {
		return deliver(&platform.Event{Type: platform.EventRuneTyped, Rune: ch})
	}
	w.w.OnTextEditing = func(text string, start, length int) bool {
		return deliver(&platform.Event{
			Type:       platform.EventTextEditing,
			Text:       text,
			CompStart:  start,
			CompLength: length,
		})
	}
	registerLifecycleWindow(w)
	w.w.OnAppPause = func() {
		w.emitLifecycle(platform.LifecycleEvent{Kind: platform.LifecyclePause}, platform.LifecycleBackground)
	}
	w.w.OnAppResume = func() {
		w.emitLifecycle(platform.LifecycleEvent{Kind: platform.LifecycleResume}, platform.LifecycleActive)
	}
	w.w.OnOrientationChanged = func(v int) {
		appOrientation.set(orientationFromSDL(v))
	}
	w.w.OnAppLowMemory = func() {
		w.emitLifecycle(platform.LifecycleEvent{Kind: platform.LifecycleLowMemory}, appLifecycle.State())
	}
	w.w.OnAppTerminating = func() {
		w.emitLifecycle(platform.LifecycleEvent{Kind: platform.LifecycleDestroy}, platform.LifecycleTerminating)
	}
	w.w.OnResized = func(wpx, hpx int32) {
		scale := w.Scale()
		deliver(&platform.Event{Type: platform.EventResize,
			W: int32(float32(wpx) / scale), H: int32(float32(hpx) / scale)})
	}
	if os.Getenv("MEUI_LAYOUT_DEBUG") != "" {
		fmt.Printf("[bindInput] hooks assigned: onMouseDown=%v\n", w.w.OnMouseDown != nil)
	}
	// Frame-indexed replay: recorded events are pushed through the SAME
	// live hooks (queue → dispatch → hooks → sink) one per rendered frame.
	if replayFile := os.Getenv("MEUI_REPLAY_EVENTS"); replayFile != "" {
		w.bindReplay(replayFile)
	}
}

// dispatchKeyDown is the POLICY for one raw key-down, and it is a method rather than a closure body so
// the order can be tested without an SDL window: the caller supplies the delivery.
//
// The event goes to the toolkit FIRST, carrying any keymap actions. Only when nothing took the key do
// the keymap's own commands run. The other order shipped: the keymap ran before delivery and acted on
// Escape itself, so the toolkit's universal Escape — cancel a drag, dismiss a dialog, close a dropdown
// — was unreachable in every desktop app, and Escape destroyed the window with its dialog still open.
func (w *Window) dispatchKeyDown(key mobilegles.Keycode, mod mobilegles.KeyMod, repeat bool, deliver func(*platform.Event) bool) bool {
	actions := keymap.Default().MatchAll(platform.KeyCode(key), platform.Modifiers(mod))
	ev := &platform.Event{Type: platform.EventKeyDown, Key: platform.KeyCode(key), Mods: platform.Modifiers(mod), Repeat: repeat}
	if len(actions) > 0 {
		ev.Actions = actions
	}
	if deliver(ev) {
		return true
	}
	if repeat {
		// A held key does not re-fire a command.
		return false
	}
	// Nothing took it: the contextual actions apply in binding order — exit fullscreen only while
	// fullscreen, otherwise close the window.
	for _, action := range actions {
		switch action {
		case keymap.ActionExitFullscreen:
			if w.fullscreen {
				w.SetFullscreen(false)
				return true
			}
		case keymap.ActionCloseWindow:
			w.w.Close()
			return true
		}
	}
	return false
}

// bindReplay feeds a recorded event stream through the sink with the
// original pacing (capped at 100ms per step). Events are PUSHED into the
// native window queue so they dispatch on the render thread — the same
// path live SDL events take — keeping widget-tree mutation single-threaded.
func (w *Window) bindReplay(file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[replay] read %s: %v\n", file, err)
		return
	}
	events := platform.ParseRecordedEvents(data)
	native := w.w.Native()
	if native == nil {
		fmt.Fprintln(os.Stderr, "[replay] no native window; replay unavailable")
		return
	}
	fmt.Printf("[replay] %d events from %s (1 event/frame)\n", len(events), file)
	w.replayPending = events
	w.replayNative = native
}

// pumpReplay pushes the next recorded event (if any) into the native
// queue. Called once per rendered frame so replays are deterministic:
// capture frame N reflects the state after N replay steps.
func (w *Window) pumpReplay() {
	if w.replayIdx >= len(w.replayPending) {
		return
	}
	re := w.replayPending[w.replayIdx]
	w.replayIdx++
	w.replayNative.PushEvent(toNativeEvent(re.Ev))
	if w.replayIdx == len(w.replayPending) {
		fmt.Println("[replay] stream complete")
	}
}

// toNativeEvent converts a normalized shim event back to platform form for
// queue dispatch. Buttons are re-inflated to the SDL 1-based convention —
// toUnisonButton normalizes SDL's 1-based mouse indices to the meui
// widget convention. SDL: Left=1, MIDDLE=2, Right=3. meui (and the
// widgets' context-menu checks): LEFT=0, RIGHT=1, MIDDLE=2. A flat b-1
// used to map right->2/middle->1, so context menus fired on the MIDDLE
// button and the real right button did nothing.
func toUnisonButton(b int) int {
	switch b {
	case 1:
		return 0 // SDL left
	case 3:
		return 1 // SDL right
	case 2:
		return 2 // SDL middle
	default:
		if b > 3 {
			return b // X1/X2 and beyond: keep distinct
		}
		return b - 1
	}
}

// unisonToSDLButton inverts toUnisonButton for the event-replay path:
// meui LEFT=0/RIGHT=1/MIDDLE=2 -> SDL Left=1/Right=3/Middle=2.
func unisonToSDLButton(b int) int {
	switch b {
	case 0:
		return 1
	case 1:
		return 3
	case 2:
		return 2
	}
	if b > 2 {
		return b
	}
	return b + 1
}

// the input hooks normalize them again on the way to the sink.
func toNativeEvent(ev *platform.Event) mobilegles.Event {
	var e mobilegles.Event
	e.X, e.Y = ev.Pos.X, ev.Pos.Y
	e.Mod = mobilegles.KeyMod(ev.Mods)
	switch ev.Type {
	case platform.EventMouseDown:
		e.Type = mobilegles.EventMouseDown
		e.Button = unisonToSDLButton(ev.Button)
	case platform.EventMouseUp:
		e.Type = mobilegles.EventMouseUp
		e.Button = unisonToSDLButton(ev.Button)
	case platform.EventMouseMove, platform.EventMouseDrag:
		e.Type = mobilegles.EventMouseMove
	case platform.EventMouseWheel:
		e.Type = mobilegles.EventMouseWheel
		e.WheelX, e.WheelY = ev.DeltaX, ev.DeltaY
	case platform.EventKeyDown:
		e.Type = mobilegles.EventKeyDown
		e.Key = mobilegles.Keycode(ev.Key)
	case platform.EventKeyUp:
		e.Type = mobilegles.EventKeyUp
		e.Key = mobilegles.Keycode(ev.Key)
	case platform.EventRuneTyped:
		e.Type = mobilegles.EventTextInput
		e.Rune = ev.Rune
	case platform.EventResize:
		e.Type = mobilegles.EventResize
		e.Width, e.Height = ev.W, ev.H
	case platform.EventTouchDown:
		e.Type = mobilegles.EventTouchDown
	case platform.EventTouchUp:
		e.Type = mobilegles.EventTouchUp
	case platform.EventTouchMove:
		e.Type = mobilegles.EventTouchMove
	case platform.EventTouchCancel:
		e.Type = mobilegles.EventTouchCancel
	}
	return e
}

// lastWindow tracks the most recently created Window so that
// Start (which has no window argument) knows which one to drive.
// The original unison model is "one global app, one current
// window" so this is sufficient.
var (
	winMu      sync.Mutex
	lastWindow *Window
	// primaryWindow is the FIRST window created. It is the one that initialised
	// the renderer and owns the global SDL event pump, so it — not the most
	// recently created window — is the one Start must drive.
	primaryWindow *Window
	allWindows    []*Window
)

func trackWindow(w *Window) {
	winMu.Lock()
	if primaryWindow == nil {
		primaryWindow = w
	}
	lastWindow = w
	allWindows = append(allWindows, w)
	winMu.Unlock()
}

// primary returns the first window created, or nil.
func primary() *Window {
	winMu.Lock()
	defer winMu.Unlock()
	return primaryWindow
}

// dropWindow removes a closed window from the live registry.
func dropWindow(w *Window) {
	winMu.Lock()
	for i, x := range allWindows {
		if x == w {
			allWindows = append(allWindows[:i], allWindows[i+1:]...)
			break
		}
	}
	winMu.Unlock()
}

func dropClosedWindows() {
	winMu.Lock()
	var closed []*Window
	for i := 0; i < len(allWindows); {
		if allWindows[i].w.IsClosed() {
			closed = append(closed, allWindows[i])
			allWindows = append(allWindows[:i], allWindows[i+1:]...)
			continue
		}
		i++
	}
	winMu.Unlock()

	// Destroy AFTER releasing the registry lock: Destroy talks to SDL and GL.
	//
	// Removing a closed window from the registry without destroying it is what
	// produced the "close does not close, it freezes, cannot even drag it"
	// report: the OS window stays on screen, it is no longer in the frame loop,
	// so nothing paints it, it receives no routed events and has no hit-test
	// handler - undraggable, unclosable, frozen at its last content. The seam's
	// own contract says Close only flags and Destroy releases the resources; the
	// multi-window loop was dropping the flag-only window and never destroying.
	for _, w := range closed {
		w.w.Destroy()
	}
}

// liveWindows returns a snapshot of the currently open windows.
func liveWindows() []*Window {
	winMu.Lock()
	defer winMu.Unlock()
	out := make([]*Window, len(allWindows))
	copy(out, allWindows)
	return out
}

func currentWindow() *Window {
	winMu.Lock()
	defer winMu.Unlock()
	return lastWindow
}

// ── Custom window frame (title bar) support ─────────────────────────

// TitleBarFrame is implemented by the frame widget
// (widgets.WindowFrame) to draw a custom title bar and classify
// window-relative points for SDL hit-testing (native drag/resize).
// TitleBarFrame is the toolkit's window-chrome contract, re-exported so
// existing callers keep compiling. New code should name platform.TitleBar.
type TitleBarFrame = platform.TitleBar

// SetWindowRounded rounds the window corners at r px: the framebuffer
// clears transparent (mobilegles must be launched with
// MEUI_WINDOW_ROUNDING=1 so the OS surface has alpha) and a rounded
// background plate is drawn before the content. r <= 0 disables.
func (w *Window) SetWindowRounded(r float32) {
	w.SetWindowRoundedCorners(r, false)
}

// SetWindowRoundedCorners rounds the window at r px; topOnly rounds
// just the top corners (GNOME CSD headerbar style). r <= 0 disables.
func (w *Window) SetWindowRoundedCorners(r float32, topOnly bool) {
	if w == nil {
		return
	}
	w.windowRadius = r
	w.windowTopOnly = topOnly
	if w.w != nil {
		w.w.Transparent = r > 0
	}
}

// WindowRounded returns the configured corner radius (0 = square).
func (w *Window) WindowRounded() float32 {
	if w == nil {
		return 0
	}
	return w.windowRadius
}

// SetTitleBar installs a custom title bar: drawn above the content,
// bar clicks routed to the frame, and SDL hit-test wired so the window
// manager drags/resizes the borderless window natively.
func (w *Window) SetTitleBar(f platform.TitleBar) {
	if w == nil {
		return
	}
	w.titleBar = f
	w.titleBarVisible = true
	// Installing the bar changes the content's height by the bar (the content is
	// laid out for h-bar and drawn translated down by it), and an app can only
	// install it after the window exists. Until the next layout the tree still
	// holds a full-height geometry while the frame draws the bar over it, so for
	// a frame or two the content's top row appears where the bar should be — a
	// settled frame if nothing else damages the window. Forget the recorded
	// content size so the next frame re-lays out, and ask for the redraw that
	// carries it.
	w.storeContentSize(0, 0)
	if nl, ok := w.content.(interface{ SetNeedsLayout() }); ok {
		nl.SetNeedsLayout()
	}
	if mr, ok := w.content.(interface{ MarkForRedraw() }); ok {
		mr.MarkForRedraw()
	}
	if w.w == nil || w.w.Native() == nil {
		return
	}
	mobilegles.SetWindowHitHandler(w.w.Native(), func(x, y int32) uint32 {
		if f == nil || !w.titleBarVisible {
			return mobilegles.SDL_HITTEST_NORMAL
		}
		return f.FrameHit(float32(x), float32(y),
			float32(w.w.Width()), float32(w.w.Height()))
	})
}

// SetTitleBarVisible shows/hides the custom title bar without
// unregistering it (fullscreen, kiosk, presentation modes). Hiding
// removes the bar strip, the drag zones and the event Y-offset —
// the content re-lays out to fill the whole window on the next frame.
func (w *Window) SetTitleBarVisible(vis bool) {
	if w == nil {
		return
	}
	w.titleBarVisible = vis
}

// TitleBarVisible reports the current bar visibility.
func (w *Window) TitleBarVisible() bool { return w != nil && w.titleBarVisible }

// eventDebug logs input-dispatch details when MEUI_EVENT_DEBUG is set.
// MouseLeftDown exposes the live left-button state so the frame's
// hit-test can distinguish real presses from cursor-update calls.
func MouseLeftDown() bool { return mobilegles.MouseLeftDown() }

// VideoDriver exposes the active SDL video backend ("x11",
// "wayland", ...) for backend-dependent input behavior.
func VideoDriver() string { return mobilegles.VideoDriver() }

func eventDebug(format string, args ...any) {
	if envGet("MEUI_EVENT_DEBUG") != "" {
		log.Printf("[shim] "+format, args...)
	}
}

// edgeCursorName maps an Edge* mask to a system cursor name.
func edgeCursorName(edge uint32) string {
	top := edge&mobilegles.EdgeTop != 0
	bot := edge&mobilegles.EdgeBot != 0
	left := edge&mobilegles.EdgeLeft != 0
	right := edge&mobilegles.EdgeRight != 0
	switch {
	case (top || bot) && (left || right):
		// Corners. The naming follows the toolkit's convention, which the
		// original cursor images define: resizeLD is the NW-SE arrow (it
		// points north-west and south-east) for the top-left and
		// bottom-right corners, resizeRD the NE-SW one for the others.
		// mobilegles maps resizeLD -> SDL_NWSE_RESIZE, resizeRD -> NESW.
		// These four were swapped here once: every corner showed the other
		// diagonal.
		if (top && left) || (bot && right) {
			return "resizeLD"
		}
		return "resizeRD"
	case top || bot:
		return "resizeV"
	case left || right:
		return "resizeH"
	}
	return ""
}

// stallBudget is the per-window frame budget, from MEUI_STALL_MS. 0 (default)
// disables the watchdog: it is a diagnostic, not a policy, and a slow frame is
// not by itself a fault.
func stallBudget() time.Duration {
	ms, err := strconv.Atoi(os.Getenv("MEUI_STALL_MS"))
	if err != nil || ms <= 0 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

var lastStallReport time.Time

// reportStall dumps every goroutine stack when a window's frame blows its
// budget. A frame loop that stops advancing freezes EVERY window while the SDL
// pump keeps delivering input, so this trace is the only way to tell a stalled
// loop from a present that never happens — both look like "input works, the
// render does not".
func reportStall(w *Window, spent, budget time.Duration) {
	if time.Since(lastStallReport) < 10*time.Second {
		return
	}
	lastStallReport = time.Now()
	fmt.Fprintf(os.Stderr, "[stall] window %q frame took %s (budget %s) — all goroutine stacks follow\n", w.Title(), spent, budget)
	buf := make([]byte, 1<<20)
	os.Stderr.Write(buf[:runtime.Stack(buf, true)])
}
