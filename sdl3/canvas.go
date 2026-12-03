package sdl3

import (
	"github.com/sixnineone/meui/graphics"
	"github.com/sixnineone/mobilegles"

	"github.com/sixnineone/meui-gl/render"
)

// wrapCanvas adapts the renderer canvas the window host owns into a seam
// canvas, so the toolkit's Drawable paints through the Device contract.
func wrapCanvas(c *mobilegles.Canvas) *graphics.Canvas {
	return graphics.NewCanvas(render.Wrap(c))
}
