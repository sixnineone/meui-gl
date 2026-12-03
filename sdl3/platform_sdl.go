package sdl3

// SDL3 bindings for the PLATFORM side of the seam: displays and content scale,
// power, the system theme, haptics and URL opening.
//
// They live here rather than in mobilegles because mobilegles is the RENDERER
// (windowing and GL) while this package is the platform adapter, and the seam's
// capabilities are platform concerns. Both dlopen the same libSDL3.so, so the
// library's state is shared; only the symbol table is written twice.
//
// Nothing here is cgo, on purpose: the toolkit and its adapters stay
// CGO_ENABLED=0 on the desktop (BUILD.md), and scripts/check-nocgo.sh fails the
// build if that stops being true.

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/sixnineone/meui/graphics"
	"github.com/sixnineone/meui/platform"
	"github.com/sixnineone/mobilegles"
)

var (
	sdlPlatOnce sync.Once
	sdlPlatLib  uintptr
	sdlPlatErr  error

	SDL_GetError                     func() uintptr
	SDL_ClearError                   func() bool
	SDL_free                         func(p uintptr)
	SDL_GetDisplays                  func(count *int32) uintptr
	SDL_GetPrimaryDisplay            func() uint32
	SDL_GetDisplayForRect            func(rect uintptr) uint32
	SDL_GetDisplayName               func(id uint32) uintptr
	SDL_GetDisplayContentScale       func(id uint32) float32
	SDL_GetCurrentDisplayOrientation func(id uint32) int32
	SDL_GetPowerInfo                 func(seconds *int32, percent *int32) int32
	SDL_GetSystemTheme               func() int32
	SDL_OpenURL                      func(url uintptr) bool
	SDL_GetHaptics                   func(count *int32) uintptr
	SDL_OpenHaptic                   func(id uint32) unsafe.Pointer
	SDL_CloseHaptic                  func(h unsafe.Pointer)
	SDL_PlayHapticRumble             func(h unsafe.Pointer, strength float32, length uint32) bool
	SDL_InitSubSystem                func(flags uint32) bool
	SDL_GetSensors                   func(count *int32) uintptr
	SDL_OpenSensor                   func(id uint32) unsafe.Pointer
	SDL_CloseSensor                  func(s unsafe.Pointer)
	SDL_GetSensorType                func(s unsafe.Pointer) int32
	SDL_GetSensorName                func(s unsafe.Pointer) uintptr
)

// loadSDLPlatform dlopens libSDL3.so once and registers the platform symbols.
// A missing symbol is not fatal: the capability that needs it answers
// (nil, false), which is the contract.
func loadSDLPlatform() error {
	sdlPlatOnce.Do(func() {
		sdlPlatLib, sdlPlatErr = purego.Dlopen("libSDL3.so", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if sdlPlatErr != nil {
			sdlPlatLib, sdlPlatErr = purego.Dlopen("libSDL3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		}
		if sdlPlatErr != nil {
			return
		}
		reg := func(fn any, name string) {
			if sym, err := purego.Dlsym(sdlPlatLib, name); err == nil && sym != 0 {
				purego.RegisterFunc(fn, sym)
			}
		}
		reg(&SDL_GetError, "SDL_GetError")
		reg(&SDL_ClearError, "SDL_ClearError")
		reg(&SDL_free, "SDL_free")
		reg(&SDL_GetDisplays, "SDL_GetDisplays")
		reg(&SDL_GetPrimaryDisplay, "SDL_GetPrimaryDisplay")
		reg(&SDL_GetDisplayForRect, "SDL_GetDisplayForRect")
		reg(&SDL_GetDisplayName, "SDL_GetDisplayName")
		reg(&SDL_GetDisplayContentScale, "SDL_GetDisplayContentScale")
		reg(&SDL_GetCurrentDisplayOrientation, "SDL_GetCurrentDisplayOrientation")
		reg(&SDL_GetPowerInfo, "SDL_GetPowerInfo")
		reg(&SDL_GetSystemTheme, "SDL_GetSystemTheme")
		reg(&SDL_OpenURL, "SDL_OpenURL")
		reg(&SDL_GetHaptics, "SDL_GetHaptics")
		reg(&SDL_OpenHaptic, "SDL_OpenHaptic")
		reg(&SDL_CloseHaptic, "SDL_CloseHaptic")
		reg(&SDL_PlayHapticRumble, "SDL_PlayHapticRumble")
		reg(&SDL_InitSubSystem, "SDL_InitSubSystem")
		reg(&SDL_GetSensors, "SDL_GetSensors")
		reg(&SDL_OpenSensor, "SDL_OpenSensor")
		reg(&SDL_CloseSensor, "SDL_CloseSensor")
		reg(&SDL_GetSensorType, "SDL_GetSensorType")
		reg(&SDL_GetSensorName, "SDL_GetSensorName")
		reg(&SDL_ShowOpenFileDialog, "SDL_ShowOpenFileDialog")
		reg(&SDL_ShowSaveFileDialog, "SDL_ShowSaveFileDialog")
	})
	return sdlPlatErr
}

// --- small C helpers ------------------------------------------------------

// cString copies a NUL-terminated C string.
func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Pointer(p + uintptr(n))) != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
}

// withCString runs fn with a NUL-terminated copy of s, which stays alive for the
// duration of the call.
func withCString(s string, fn func(p uintptr)) {
	b := append([]byte(s), 0)
	fn(uintptr(unsafe.Pointer(&b[0])))
	// Keep b reachable until after the call.
	_ = b[len(b)-1]
}

func sdlError() string {
	if SDL_GetError == nil {
		return "no error accessor"
	}
	return cString(SDL_GetError())
}

// --- displays and content scale -------------------------------------------

// displays enumerates SDL's displays. SDL_GetDisplays returns a malloc'd array
// the caller frees, so it is copied and freed immediately.
func displays() []*platform.Display {
	if loadSDLPlatform() != nil || SDL_GetDisplays == nil {
		return nil
	}
	var n int32
	p := SDL_GetDisplays(&n)
	if p == 0 || n <= 0 {
		return nil
	}
	ids := make([]uint32, n)
	copy(ids, unsafe.Slice((*uint32)(unsafe.Pointer(p)), n))
	if SDL_free != nil {
		SDL_free(p)
	}
	out := make([]*platform.Display, 0, n)
	for _, id := range ids {
		name := ""
		if SDL_GetDisplayName != nil {
			name = cString(SDL_GetDisplayName(id))
		}
		scale := displayContentScale(id)
		out = append(out, platform.NewDisplay(int(id), name, scale, scale))
	}
	return out
}

// Displays reports the real displays and their content scale, which is what
// makes Window.Scale() — and therefore HiDPI — real. Before this it was a stub
// that always said 1.0 (REVIEW.md §8).
func (a *App) Displays() []*platform.Display {
	if ds := displays(); len(ds) > 0 {
		return ds
	}
	// No window yet, or SDL has not initialised video: report the default
	// rather than an empty list, because callers index into it.
	return []*platform.Display{platform.NewDisplay(0, "", 1, 1)}
}

// contentScaleFn, when a backend installs one, overrides the display content
// scale. Android sets it to 1: the adapter already reports physical density via
// Window.Scale() and scales the canvas once, so letting meui.Window also scale
// the theme exactly doubles every theme-sized label.
var contentScaleFn func(uint32) float32

func displayContentScale(id uint32) float32 {
	if contentScaleFn != nil {
		return contentScaleFn(id)
	}
	if SDL_GetDisplayContentScale != nil {
		return SDL_GetDisplayContentScale(id)
	}
	return 1
}

// installDisplayLookup points the seam's package-level lookup at SDL, so the
// toolkit's window (which holds no App) gets the scale of the monitor it is on.
func installDisplayLookup() {
	platform.SetBestDisplayForRect(func(r graphics.Rect) *platform.Display {
		if loadSDLPlatform() == nil && SDL_GetDisplayForRect != nil {
			rect := [4]int32{int32(r.X), int32(r.Y), int32(r.Width), int32(r.Height)}
			if id := SDL_GetDisplayForRect(uintptr(unsafe.Pointer(&rect[0]))); id != 0 {
				scale := displayContentScale(id)
				name := ""
				if SDL_GetDisplayName != nil {
					name = cString(SDL_GetDisplayName(id))
				}
				return platform.NewDisplay(int(id), name, scale, scale)
			}
		}
		if ds := displays(); len(ds) > 0 {
			return ds[0]
		}
		return platform.NewDisplay(0, "", 1, 1)
	})
}

// DisplayOrientation reports how the display is held. It is per-display; the
// primary is the useful default for an app.
func (a *App) DisplayOrientation() platform.Orientation {
	return sdlOrientationValue()
}

func sdlOrientationValue() platform.Orientation {
	if loadSDLPlatform() != nil || SDL_GetCurrentDisplayOrientation == nil {
		return platform.OrientationUnknown
	}
	id := uint32(0)
	if SDL_GetPrimaryDisplay != nil {
		id = SDL_GetPrimaryDisplay()
	}
	switch SDL_GetCurrentDisplayOrientation(id) {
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

// --- power ----------------------------------------------------------------

type sdlPower struct{}

// Info reads SDL's power state. Seconds and Percent are -1 when SDL does not
// know, which is the seam's "unknown" convention.
func (sdlPower) Info() platform.PowerInfo {
	info := platform.PowerInfo{State: platform.PowerUnknown, Seconds: -1, Percent: -1}
	if loadSDLPlatform() != nil || SDL_GetPowerInfo == nil {
		return info
	}
	var secs, pct int32 = -1, -1
	switch SDL_GetPowerInfo(&secs, &pct) {
	case 1:
		info.State = platform.PowerOnBattery
	case 2:
		info.State = platform.PowerNoBattery
	case 3:
		info.State = platform.PowerCharging
	case 4:
		info.State = platform.PowerCharged
	}
	info.Seconds, info.Percent = int(secs), int(pct)
	return info
}

func (a *App) Power() (platform.Power, bool) {
	if loadSDLPlatform() != nil || SDL_GetPowerInfo == nil {
		return nil, false
	}
	return sdlPower{}, true
}

// --- system theme ---------------------------------------------------------

// SystemTheme reports the OS's light/dark preference.
func (a *App) SystemTheme() platform.SystemTheme {
	if loadSDLPlatform() != nil || SDL_GetSystemTheme == nil {
		return platform.ThemeUnknown
	}
	switch SDL_GetSystemTheme() {
	case 1:
		return platform.ThemeLight
	case 2:
		return platform.ThemeDark
	default:
		return platform.ThemeUnknown
	}
}

// --- haptics --------------------------------------------------------------

// sdlHaptics plays a named effect as a rumble: SDL's portable haptic surface is
// strength plus duration, and the seam's names map onto it. A device with no
// vibrator answers Supported() false and Play is a no-op, so an app never has to
// branch on the platform.
type sdlHaptics struct {
	mu sync.Mutex
	h  unsafe.Pointer
}

func (s *sdlHaptics) device() unsafe.Pointer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.h != nil {
		return s.h
	}
	if SDL_GetHaptics == nil || SDL_OpenHaptic == nil {
		return nil
	}
	var n int32
	p := SDL_GetHaptics(&n)
	if p == 0 || n <= 0 {
		return nil
	}
	ids := make([]uint32, n)
	copy(ids, unsafe.Slice((*uint32)(unsafe.Pointer(p)), n))
	if SDL_free != nil {
		SDL_free(p)
	}
	s.h = SDL_OpenHaptic(ids[0])
	return s.h
}

func (s *sdlHaptics) Supported() bool { return s.device() != nil }

func (s *sdlHaptics) Play(effect platform.Haptic) error {
	h := s.device()
	if h == nil {
		return nil // no vibrator: not an error, just nothing to do
	}
	if SDL_PlayHapticRumble == nil {
		return fmt.Errorf("haptics: SDL_PlayHapticRumble is unavailable")
	}
	strength, ms := float32(0.6), uint32(20)
	switch effect {
	case platform.HapticTap:
		strength, ms = 0.4, 20
	case platform.HapticClick:
		strength, ms = 0.6, 15
	case platform.HapticSuccess:
		strength, ms = 0.8, 60
	case platform.HapticWarning:
		strength, ms = 1.0, 40
	case platform.HapticFailure:
		strength, ms = 1.0, 120
	}
	if !SDL_PlayHapticRumble(h, strength, ms) {
		return fmt.Errorf("haptics: SDL_PlayHapticRumble failed: %s", sdlError())
	}
	return nil
}

func (a *App) sdlHapticsAccessor() (platform.Haptics, bool) {
	if loadSDLPlatform() != nil || SDL_GetHaptics == nil {
		return nil, false
	}
	h := &sdlHaptics{}
	if !h.Supported() {
		return nil, false
	}
	return h, true
}

// --- sensors --------------------------------------------------------------

// SDL_INIT_SENSOR (SDL_init.h). SDL_GetSensors needs the subsystem up.
const sdlInitSensor = 0x00008000

// sensorKindForType maps SDL_SensorType onto the seam's neutral kinds. The
// left/right Joy-Con variants are the same physical quantity, so they map onto
// the same kind — an app asking for the gyroscope should get whichever one the
// device has.
func sensorKindForType(t int32) (platform.SensorKind, bool) {
	switch t {
	case 1, 3, 5: // SDL_SENSOR_ACCEL, _ACCEL_L, _ACCEL_R
		return platform.SensorAccelerometer, true
	case 2, 4, 6: // SDL_SENSOR_GYRO, _GYRO_L, _GYRO_R
		return platform.SensorGyroscope, true
	default:
		return 0, false
	}
}

type sensorSub struct {
	kind platform.SensorKind
	fn   func(platform.SensorSample)
}

// sdlSensors is the seam's Sensors over SDL's sensor subsystem.
//
// Samples arrive through the event pump — mobilegles decodes
// SDL_EVENT_SENSOR_UPDATE and hands it here — so they are delivered on the UI
// thread in the same serialized pass as input. That is why there is no polling
// goroutine: a second thread reading SDL would be both untestable and against
// the seam's threading promise.
type sdlSensors struct {
	mu   sync.Mutex
	open map[uint32]*sensorSub
}

// sdlSensorsInstance is a singleton: SetSensorHandler is global, so there must
// be exactly one registry behind it, or a second App.Sensors() call would
// replace the first's dispatcher.
var (
	sdlSensorsMu       sync.Mutex
	sdlSensorsInstance *sdlSensors
)

func getSensors() *sdlSensors {
	sdlSensorsMu.Lock()
	defer sdlSensorsMu.Unlock()
	if sdlSensorsInstance == nil {
		sdlSensorsInstance = &sdlSensors{}
	}
	return sdlSensorsInstance
}

// sensorIDs lists the ids of the sensors matching kind, with the subsystem
// initialised. SDL_GetSensors returns a malloc'd array the caller frees.
func (s *sdlSensors) sensorIDs(kind platform.SensorKind) []uint32 {
	if loadSDLPlatform() != nil || SDL_GetSensors == nil {
		return nil
	}
	if SDL_InitSubSystem != nil {
		SDL_InitSubSystem(sdlInitSensor)
	}
	var n int32
	p := SDL_GetSensors(&n)
	if p == 0 || n <= 0 {
		return nil
	}
	ids := make([]uint32, n)
	copy(ids, unsafe.Slice((*uint32)(unsafe.Pointer(p)), n))
	if SDL_free != nil {
		SDL_free(p)
	}
	var out []uint32
	for _, id := range ids {
		h := SDL_OpenSensor(id)
		if h == nil {
			continue
		}
		t := int32(-1)
		if SDL_GetSensorType != nil {
			t = SDL_GetSensorType(h)
		}
		if SDL_CloseSensor != nil {
			SDL_CloseSensor(h)
		}
		if k, ok := sensorKindForType(t); ok && k == kind {
			out = append(out, id)
		}
	}
	return out
}

func (s *sdlSensors) Has(kind platform.SensorKind) bool {
	return len(s.sensorIDs(kind)) > 0
}

// SensorName is the device's own name for its first sensor of a kind, which is
// useful in a diagnostics view. Empty when there is none.
func (s *sdlSensors) SensorName(kind platform.SensorKind) string {
	ids := s.sensorIDs(kind)
	if len(ids) == 0 || SDL_GetSensorName == nil {
		return ""
	}
	h := SDL_OpenSensor(ids[0])
	if h == nil {
		return ""
	}
	defer func() {
		if SDL_CloseSensor != nil {
			SDL_CloseSensor(h)
		}
	}()
	return cString(SDL_GetSensorName(h))
}

func (s *sdlSensors) Start(kind platform.SensorKind, fn func(platform.SensorSample)) (func(), error) {
	if fn == nil {
		return nil, fmt.Errorf("sensors: nil callback")
	}
	ids := s.sensorIDs(kind)
	if len(ids) == 0 {
		return nil, fmt.Errorf("sensors: no %s on this device", kind)
	}
	id := ids[0]
	h := SDL_OpenSensor(id)
	if h == nil {
		return nil, fmt.Errorf("sensors: could not open the %s (id %d): %s", kind, id, sdlError())
	}

	s.mu.Lock()
	if s.open == nil {
		s.open = map[uint32]*sensorSub{}
	}
	s.open[id] = &sensorSub{kind: kind, fn: fn}
	s.mu.Unlock()
	s.installDispatch()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.open, id)
			remaining := len(s.open)
			s.mu.Unlock()
			if SDL_CloseSensor != nil {
				SDL_CloseSensor(h)
			}
			if remaining == 0 {
				mobilegles.SetSensorHandler(nil)
			}
		})
	}, nil
}

// installDispatch points the pump's sensor handler at this registry. It is
// idempotent, and it is re-installed on every Start so that a handler cleared by
// a previous stop comes back.
func (s *sdlSensors) installDispatch() {
	mobilegles.SetSensorHandler(func(id uint32, values [6]float32) {
		s.mu.Lock()
		sub := s.open[id]
		s.mu.Unlock()
		if sub == nil {
			return
		}
		// The pump calls this on the UI thread, so the app's callback runs
		// there too — the seam's threading promise, with no marshalling.
		sub.fn(platform.SensorSample{
			Kind: sub.kind,
			X:    float64(values[0]),
			Y:    float64(values[1]),
			Z:    float64(values[2]),
			At:   time.Now(),
		})
	})
}

func (a *App) sdlSensors() (platform.Sensors, bool) {
	if loadSDLPlatform() != nil || SDL_GetSensors == nil {
		return nil, false
	}
	s := getSensors()
	// Report unavailable when the device has no accelerometer or gyroscope at
	// all, so an app can branch once instead of probing per kind.
	if !s.Has(platform.SensorAccelerometer) && !s.Has(platform.SensorGyroscope) {
		return nil, false
	}
	return s, true
}

// --- opening a URL --------------------------------------------------------

func openURL(url string) error {
	if loadSDLPlatform() != nil || SDL_OpenURL == nil {
		return fmt.Errorf("openurl: SDL_OpenURL is unavailable")
	}
	var err error
	withCString(url, func(p uintptr) {
		if !SDL_OpenURL(p) {
			err = fmt.Errorf("openurl: SDL_OpenURL(%q) failed: %s", url, sdlError())
		}
	})
	return err
}

// installOpenURL points the seam's package-level opener at SDL, which works on
// Android and iOS too — where the exec-based fallback has nothing to run.
func installOpenURL() { platform.SetOpenURL(openURL) }
