//go:build !linux || android

package sdl3

import "github.com/sixnineone/meui/platform"

// newTray reports no tray support off Linux. SDL3 has no tray API, and the
// StatusNotifierItem protocol the Linux backend speaks is freedesktop-specific,
// so there is nothing to fall back to — App.Tray's contract is that this reports
// false rather than handing back an icon that never appears.
func newTray(title string) (platform.Tray, bool) { return nil, false }
