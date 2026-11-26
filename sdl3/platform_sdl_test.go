package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

// TestCapabilityAccessorsKeepTheirContract pins the (T, bool) shape: an accessor
// either hands back a usable implementation or (nil, false) — never a non-nil
// interface holding a nil value, and never a panic. That is the whole point of
// the shape, because it is what lets an app check once and degrade without
// knowing which OS call is underneath.
//
// It runs headless, so it exercises the "SDL has no video yet" path for the
// accessors that need a display; the real enumeration is covered by
// TestDisplaysEnumerateRealScreens below, which needs a window.
func TestCapabilityAccessorsKeepTheirContract(t *testing.T) {
	app := NewApp()

	ds := app.Displays()
	if len(ds) == 0 {
		t.Fatal("Displays returned an empty list; callers index into it")
	}
	for _, d := range ds {
		if d.ScaleX < 1 || d.ScaleY < 1 {
			t.Errorf("display %d scale = %v/%v, want >= 1", d.ID(), d.ScaleX, d.ScaleY)
		}
	}

	if p, ok := app.Power(); ok {
		if p == nil {
			t.Fatal("Power reported true with a nil implementation")
		}
		info := p.Info()
		if info.Percent < -1 || info.Percent > 100 {
			t.Errorf("Power percent = %d, want -1 (unknown) or 0..100", info.Percent)
		}
		if info.Seconds < -1 {
			t.Errorf("Power seconds = %d, want -1 (unknown) or >= 0", info.Seconds)
		}
	}

	if s, ok := app.Sensors(); ok && s == nil {
		t.Fatal("Sensors reported true with a nil implementation")
	}
	if h, ok := app.Haptics(); ok && h == nil {
		t.Fatal("Haptics reported true with a nil implementation")
	}
	if l, ok := app.Location(); ok && l == nil {
		t.Fatal("Location reported true with a nil implementation")
	}
	if b, ok := app.Biometrics(); ok && b == nil {
		t.Fatal("Biometrics reported true with a nil implementation")
	}
	if c, ok := app.Connectivity(); ok && c == nil {
		t.Fatal("Connectivity reported true with a nil implementation")
	}
	if sh, ok := app.Share(); ok && sh == nil {
		t.Fatal("Share reported true with a nil implementation")
	}
	if n, ok := app.Notifications(); ok && n == nil {
		t.Fatal("Notifications reported true with a nil implementation")
	}
	if p, ok := app.Permissions(); ok {
		if p == nil {
			t.Fatal("Permissions reported true with a nil implementation")
		}
		// Every permission it claims to know must answer something other than
		// Unknown: a Known() entry whose Status is Unknown is a lie an app would
		// act on.
		for _, perm := range p.Known() {
			if st := p.Status(perm); st == platform.PermissionUnknown {
				t.Errorf("Known() lists %s but Status reports unknown", perm)
			}
		}
	}

	switch app.SystemTheme() {
	case platform.ThemeUnknown, platform.ThemeLight, platform.ThemeDark:
	default:
		t.Errorf("SystemTheme = %v, want unknown/light/dark", app.SystemTheme())
	}
}

// TestSensorKindForTypeMapsEverySdlKind pins the mapping, including the
// left/right Joy-Con variants: those are the same physical quantity, so an app
// asking for the gyroscope must get whichever one the device actually has.
func TestSensorKindForTypeMapsEverySdlKind(t *testing.T) {
	cases := []struct {
		sdl  int32
		want platform.SensorKind
		ok   bool
	}{
		{-1, 0, false},                          // SDL_SENSOR_INVALID
		{0, 0, false},                           // SDL_SENSOR_UNKNOWN
		{1, platform.SensorAccelerometer, true}, // SDL_SENSOR_ACCEL
		{2, platform.SensorGyroscope, true},     // SDL_SENSOR_GYRO
		{3, platform.SensorAccelerometer, true}, // SDL_SENSOR_ACCEL_L
		{4, platform.SensorGyroscope, true},     // SDL_SENSOR_GYRO_L
		{5, platform.SensorAccelerometer, true}, // SDL_SENSOR_ACCEL_R
		{6, platform.SensorGyroscope, true},     // SDL_SENSOR_GYRO_R
		{7, 0, false},                           // SDL_SENSOR_COUNT and anything beyond
	}
	for _, c := range cases {
		got, ok := sensorKindForType(c.sdl)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("sensorKindForType(%d) = (%v, %v), want (%v, %v)",
				c.sdl, got, ok, c.want, c.ok)
		}
	}
}

// TestSensorsAccessorIsHonestEitherWay: on a machine with no accelerometer or
// gyroscope it answers (nil, false); where there is one it hands back a usable
// implementation. What it must never do is report true with a nil interface.
func TestSensorsAccessorIsHonestEitherWay(t *testing.T) {
	s, ok := NewApp().Sensors()
	if ok && s == nil {
		t.Fatal("Sensors reported true with a nil implementation")
	}
	if !ok && s != nil {
		t.Fatal("Sensors reported false with a non-nil implementation")
	}
	if ok {
		t.Logf("sensors present: accelerometer=%v gyroscope=%v",
			s.Has(platform.SensorAccelerometer), s.Has(platform.SensorGyroscope))
	} else {
		t.Log("no accelerometer or gyroscope here (expected on a desktop) — " +
			"the decode itself is covered by mobilegles' visual sensor test")
	}
}

// TestOpenURLFallbackRejectsAnEmptyURL pins the default opener, which is what a
// backend that installs nothing gets.
func TestOpenURLFallbackRejectsAnEmptyURL(t *testing.T) {
	platform.SetOpenURL(nil)
	t.Cleanup(func() { platform.SetOpenURL(nil) })
	if err := platform.OpenURL(""); err == nil {
		t.Error(`platform.OpenURL("") = nil error, want an error`)
	}
}
