package sdl3

import (
	"github.com/sixnineone/meui/platform"
	mobilegles "github.com/sixnineone/meui-render-gl"
)

// Install the SDL clipboard as the toolkit's OS-clipboard backend. The memory
// mirror in platform.Clipboard remains the fallback when SDL has no text.
func init() {
	platform.SetClipboardIO(mobilegles.GetClipboardText, mobilegles.SetClipboardText)
}
