package sdl3

import "testing"

// TestMouseButtonNormalization pins the SDL→meui button mapping. The
// historic flat b-1 mapped SDL right(3)→2 and middle(2)→1, so widgets
// checking RIGHT==1 (context menus) opened on the MIDDLE button.
func TestMouseButtonNormalization(t *testing.T) {
	cases := []struct {
		sdl, want int
		name      string
	}{
		{1, 0, "left"},
		{2, 2, "middle"},
		{3, 1, "right (context menu)"},
	}
	for _, c := range cases {
		if got := toUnisonButton(c.sdl); got != c.want {
			t.Errorf("toUnisonButton(%d) [%s] = %d, want %d", c.sdl, c.name, got, c.want)
		}
		if back := unisonToSDLButton(c.want); back != c.sdl {
			t.Errorf("unisonToSDLButton(%d) = %d, want %d (replay round-trip)", c.want, back, c.sdl)
		}
	}
}
