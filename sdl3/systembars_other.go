//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

// SystemBars is absent on a desktop: there are no system bars, so there is nothing to
// draw behind and nothing to style. Reporting false is the honest answer, and it is what
// an app checks before asking.
func (a *App) SystemBars() (platform.SystemBars, bool) { return nil, false }
