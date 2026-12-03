package sdl3

import (
	"testing"

	mobilegles "github.com/sixnineone/meui-render-gl"
)

// The window's edge zones must map to the right diagonal. The toolkit's
// convention (from the original cursor images) is: resizeLD is the NW-SE
// arrow, used for the top-left and bottom-right corners; resizeRD is NE-SW,
// used for the other two. All four corners were swapped here once, so this
// pins each one.
func TestEdgeCursorNamesForEveryZone(t *testing.T) {
	const (
		Top   = mobilegles.EdgeTop
		Bot   = mobilegles.EdgeBot
		Left  = mobilegles.EdgeLeft
		Right = mobilegles.EdgeRight
	)
	cases := []struct {
		edge uint32
		want string
		why  string
	}{
		{Top, "resizeV", "top edge"},
		{Bot, "resizeV", "bottom edge"},
		{Left, "resizeH", "left edge"},
		{Right, "resizeH", "right edge"},
		{Top | Left, "resizeLD", "top-left corner: NW-SE"},
		{Bot | Right, "resizeLD", "bottom-right corner: NW-SE"},
		{Top | Right, "resizeRD", "top-right corner: NE-SW"},
		{Bot | Left, "resizeRD", "bottom-left corner: NE-SW"},
	}
	for _, c := range cases {
		if got := edgeCursorName(c.edge); got != c.want {
			t.Errorf("%s (edge %d): %q, want %q", c.why, c.edge, got, c.want)
		}
	}
	// The names must be ones the backend can actually map.
	known := map[string]bool{}
	for _, n := range mobilegles.KnownCursorNames() {
		known[n] = true
	}
	for _, c := range cases {
		if n := edgeCursorName(c.edge); n != "" && !known[n] {
			t.Errorf("edge cursor %q has no backend mapping", n)
		}
	}
}
