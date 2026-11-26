//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

// Connectivity, Share and Notifications are unavailable on this backend.
//
// A desktop has all three in some form, but they are not uniform enough to
// pretend otherwise: Linux notifications need a session bus, sharing is whatever
// the desktop environment offers, and connectivity is a routing question. Each
// accessor answers false so an app's `if c, ok := app.Connectivity(); ok` simply
// skips it — which is the whole point of the shape.
func (a *App) Connectivity() (platform.Connectivity, bool)   { return nil, false }
func (a *App) Share() (platform.Share, bool)                 { return nil, false }
func (a *App) Notifications() (platform.Notifications, bool) { return nil, false }
func (a *App) Location() (platform.Location, bool)           { return nil, false }
func (a *App) Biometrics() (platform.Biometrics, bool)       { return nil, false }
