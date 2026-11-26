//go:build visual

package sdl3

import "testing"

// TestDisplaysEnumerateRealScreens needs a window, because SDL_GetDisplays
// requires the video subsystem and the first window initialises it. It asserts
// the REAL path — a named display with a positive content scale — which is what
// makes Window.Scale() (HiDPI) real instead of the scale-1.0 stub it used to be.
func TestDisplaysEnumerateRealScreens(t *testing.T) {
	w, err := NewWindowSized("displays-probe", 320, 240)
	if err != nil {
		t.Skipf("no window: %v", err)
	}
	defer w.Close()

	ds := NewApp().Displays()
	if len(ds) == 0 {
		t.Fatal("Displays returned nothing after a window existed")
	}
	if ds[0].Name == "" {
		t.Errorf("display 0 has no name: %+v", ds[0])
	}
	if ds[0].ScaleX < 1 {
		t.Errorf("display 0 scale = %v, want >= 1", ds[0].ScaleX)
	}
	t.Logf("display 0: id=%d name=%q scale=%v", ds[0].ID(), ds[0].Name, ds[0].ScaleX)
}
