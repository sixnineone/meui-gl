package render

import (
	"math"
	"testing"

	. "github.com/sixnineone/meui/graphics"
)

func TestFontScaleForMatrix(t *testing.T) {
	cases := []struct {
		name string
		m    Matrix
		want float32
	}{
		{"identity", NewMatrix(), 1},
		{"uniform 2.625", Matrix{2.625, 0, 0, 0, 2.625, 0, 0, 0, 1}, 2.625},
		{"translation only", Matrix{1, 0, 48, 0, 1, 32, 0, 0, 1}, 1},
		{"rotation", Matrix{0, -1, 0, 1, 0, 0, 0, 0, 1}, 1},
		{"non-uniform", Matrix{2, 0, 0, 0, 3, 0, 0, 0, 1}, 2.5},
		{"degenerate", Matrix{0, 0, 0, 0, 0, 0, 0, 0, 1}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := fontScaleForMatrix(tc.m)
			if math.Abs(float64(got-tc.want)) > 0.001 {
				t.Fatalf("fontScaleForMatrix = %v, want %v", got, tc.want)
			}
		})
	}
}
