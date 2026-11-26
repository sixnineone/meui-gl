//go:build !android

package sdl3

import (
	"github.com/sixnineone/meui/platform"
)

// Permissions is unavailable on a backend with no permission model. Desktop
// operating systems grant what they grant: there is nothing to ask, so the
// accessor answers false and an app's `if perms, ok := app.Permissions(); ok`
// simply skips the request. (macOS and Windows do gate camera and microphone,
// so this is where a desktop implementation would go when one is needed.)
func (a *App) Permissions() (platform.Permissions, bool) { return nil, false }
