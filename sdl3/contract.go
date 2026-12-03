package sdl3

import (
	"time"

	"github.com/sixnineone/meui/graphics"
	"github.com/sixnineone/meui/platform"

	"github.com/sixnineone/meui-gl/render"
)

// Compile-time proof that the SDL3 window backend satisfies its contract.
// App is the complete platform backend on desktop; on Android the Android
// module wraps *App and supplies the JNI-backed services.
var _ platform.Window = (*Window)(nil)

// --- platform.Window: desktop defaults for the mobile-capable surface ------

// windowScaleFn, when a backend installs one, reports the physical-pixel
// density of the window (1.0 = one logical unit per pixel). Android installs
// it from the activity's DisplayMetrics.
var windowScaleFn func() float32

// Scale reports the window's physical-pixel density. Desktop SDL3 reports 1.0;
// Android reports 2.625 on the Pixel 6 AVD, which is what makes a 1080px
// window a 411dp surface instead of a 1080dp one.
func (w *Window) Scale() float32 {
	if w == nil {
		return 1
	}
	if w.scale > 0 {
		return w.scale
	}
	if windowScaleFn != nil {
		if s := windowScaleFn(); s > 0 {
			w.scale = s
			return s
		}
	}
	return 1
}

// Insets returns the safe-area insets. Zero on desktop; mobile backends fill
// them in and dispatch SetOnInsets.
// FormFactor derives the behaviour axis from the window's own size and scale, so a
// resized desktop window becomes a phone without anything having to tell it.
func (w *Window) FormFactor() platform.FormFactor {
	if w == nil || w.w == nil {
		return platform.FormFactorDesktop
	}
	// Physical pixels and their density, not the already-divided logical size.
	return platform.FormFactorFor(float32(w.w.Width()), float32(w.w.Height()), w.Scale())
}

func (w *Window) Insets() platform.Insets {
	if w == nil || w.w == nil {
		return platform.Insets{}
	}
	return w.safeInsets(w.w.Width(), w.w.Height())
}

// safeInsets turns SDL's safe area into insets for a window of the given pixel
// size, plus the on-screen keyboard when the backend can report it.
func (w *Window) safeInsets(wpx, hpx int32) platform.Insets {
	in := platform.Insets{}
	gotSafe := false
	if safeInsetsFn != nil {
		if si, ok := safeInsetsFn(); ok {
			in = si
			gotSafe = true
		}
	}
	if !gotSafe && w != nil && w.w != nil && wpx > 0 && hpx > 0 {
		if sx, sy, sw, sh, ok := w.w.Native().SafeArea(); ok {
			in = insetsFromSafeArea(wpx, hpx, sx, sy, sw, sh)
		}
		// SDL cannot say: treat the whole window as safe. Insetting on a guess
		// would move content on every device that did not need it. The keyboard
		// below is still applied, because it does not come from the safe area.
	}
	in = withKeyboardInset(in)
	if s := w.Scale(); s > 1 {
		in.Left /= s
		in.Right /= s
		in.Top /= s
		in.Bottom /= s
		in.Keyboard /= s
	}
	return in
}

// safeInsetsFn, when a backend installs one, reports the system-bar and
// display-cutout insets directly. Android installs it so side gesture regions do
// not become content margins; a backend that does not install it falls back to
// SDL's conservative safe area.
var safeInsetsFn func() (platform.Insets, bool)

// keyboardInsetFn, when a backend installs one, reports the on-screen keyboard's
// height in the window's pixels. It is nil on a desktop, which has no IME, and the
// zero value then means "no keyboard" — the same thing a mobile backend reports when
// the keyboard is down.
var keyboardInsetFn func() float32

// withKeyboardInset adds the IME height to the safe-area insets.
//
// It is deliberately separate from insetsFromSafeArea, which stays a PURE function of
// (window size, SDL's rect) and is the only part the tests can pin without a device.
// The keyboard is the one non-pure input — only the platform knows it — so it is
// applied in one place, after the pure calculation, and the content rect does NOT
// shrink by it: an app may draw behind the keyboard, and one that wants to lift its
// own bar above it reads Insets.Keyboard and does so itself.
func withKeyboardInset(in platform.Insets) platform.Insets {
	if keyboardInsetFn != nil {
		in.Keyboard = keyboardInsetFn()
	}
	return in
}

// insetsFromSafeArea is the whole safe-area calculation, separated from the
// window so it can be tested without one: SDL's safe area and the window size
// in, insets out.
//
// Two defences, because a bad rect here moves every widget at once: a negative
// inset is clamped to zero, and an area that does not fit the window is treated
// as "no information" rather than propagated into the layout.
func insetsFromSafeArea(wpx, hpx, sx, sy, sw, sh int32) platform.Insets {
	if wpx <= 0 || hpx <= 0 {
		return platform.Insets{}
	}
	// A safe area that does not FIT the window is contradictory, not merely
	// large: clamping one side would leave a plausible-looking inset computed
	// from a rect we already know is wrong, which is worse than insetting
	// nothing. This is the first check for that reason.
	if sx < 0 || sy < 0 || sx+sw > wpx || sy+sh > hpx {
		return platform.Insets{}
	}
	in := platform.Insets{
		Left:   float32(sx),
		Top:    float32(sy),
		Right:  float32(wpx - (sx + sw)),
		Bottom: float32(hpx - (sy + sh)),
	}
	// An area that leaves nothing to lay out is also no information: a
	// zero-sized content rect is not a layout, it is a bug.
	if in.Left+in.Right >= float32(wpx) || in.Top+in.Bottom >= float32(hpx) {
		return platform.Insets{}
	}
	return in
}

// deliverInsets reports a change to the registered hook. It is called from the
// draw path, where the window's pixel size is known.
func (w *Window) deliverInsets(in platform.Insets) {
	if in == w.insets {
		return
	}
	w.insets = in
	if w.onInsets != nil {
		w.onInsets(in)
	}
}

// SetOnClose registers a hook consulted when the window is asked to close.
func (w *Window) SetOnClose(fn func() bool) {
	if w == nil {
		return
	}
	w.onClose = fn
}

// SetOnResize registers a hook for content-size changes.
func (w *Window) SetOnResize(fn func(graphics.Size)) {
	if w == nil {
		return
	}
	w.onResize = fn
}

// SetOnLifecycle registers a hook for lifecycle transitions. Desktop never
// delivers one; the method exists so the contract is mobile-capable.
func (w *Window) SetOnLifecycle(fn func(platform.LifecycleEvent)) {
	if w == nil {
		return
	}
	w.onLifecycle = fn
}

// SetOnInsets registers a hook for inset changes. Desktop never delivers one.
func (w *Window) SetOnInsets(fn func(platform.Insets)) {
	if w == nil {
		return
	}
	w.onInsets = fn
}

// --- platform.App ---------------------------------------------------------

// App is the SDL3 process-level backend: the event loop, the UI-thread task
// queue and the desktop OS services.
type App struct{}

// NewApp returns the SDL3 app backend.
func NewApp() *App { return &App{} }

// Run runs setup, then starts the event loop and blocks until the last window
// closes.
func (a *App) Run(setup func()) error {
	// Install the seam's package-level services before anything can call them:
	// the toolkit's window asks for the display scale and opens URLs from places
	// that hold no App (a draw callback, a markdown link).
	installDisplayLookup()
	installOpenURL()
	installDialogs()
	if setup != nil {
		setup()
	}
	Start(nil)
	return nil
}

// Quit closes every open window, which ends Run.
func (a *App) Quit() {
	for _, w := range liveWindows() {
		w.Close()
	}
}

// CreateWindow opens an SDL3 window with its own GL context.
// Only the FIRST window is the primary: it initialises the renderer and owns the
// global SDL event pump. Later windows go through the additional-window path,
// which shares that renderer and routes events to itself by window id. Creating
// every window as primary re-ran InitWindow/InitRenderer per window and left all
// but the last one black.
func (a *App) CreateWindow(opts platform.Options) (platform.Window, error) {
	return openAdditionalWindow(opts.Title, opts.Width, opts.Height)
}

// PostTask queues fn on the UI thread.
func (a *App) PostTask(fn func()) { platform.InvokeTask(fn) }

// InvokeTaskAfter queues fn on the UI thread after d.
func (a *App) InvokeTaskAfter(fn func(), d time.Duration) { platform.InvokeTaskAfter(fn, d) }

// OnUIThread reports whether the caller is on the UI thread.
func (a *App) OnUIThread() bool { return platform.OnUIThread() }

// Displays lists the real displays and their content scale — see
// platform_sdl.go. (It was a scale-1.0 stub until P4.)
//
// Clipboard returns the process clipboard.
func (a *App) Clipboard() *platform.Clipboard { return platform.GlobalClipboard }

// Dialogs returns the file-dialog provider. The stubs report "cancelled"
// until native integration lands.
func (a *App) Dialogs() platform.Dialogs { return stubDialogs{} }

type stubDialogs struct{}

// Device returns the seam device backed by this window's renderer canvas. It
// is the escape hatch for offscreen work started outside a paint pass (tools
// such as renderbar); the neutral platform.Window interface does not carry it.
func (w *Window) Device() graphics.Device {
	if w == nil || w.w == nil {
		return nil
	}
	return render.Wrap(w.w.Canvas())
}

// Tray reports no tray support: the D-Bus tray still lives in the widget layer
// (widgets/systemtray*) and moves behind this contract at P3. Reporting false is
// honest — a caller that needs a tray can then fall back.
// Tray returns a registered system-tray icon, or false when the desktop has no
// tray host. The tray is an OS capability rather than a widget, so it is reached
// here the same way permissions and notifications are; the implementation is
// Linux-only (StatusNotifierItem + DBusMenu).
func (a *App) Tray() (platform.Tray, bool) { return newTray("meui") }

func (stubDialogs) OpenDialog() *platform.OpenDialog { d := platform.NewOpenDialog(); return &d }
func (stubDialogs) SaveDialog() *platform.SaveDialog { d := platform.NewSaveDialog(); return &d }
