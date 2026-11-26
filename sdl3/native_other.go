//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

// Native is unavailable: this backend has no native platform object to hand out.
// An app that needs one is asking for platform-specific code, and on the desktop
// it should use the platform's own bindings directly.
func (a *App) Native() (platform.Native, bool) { return nil, false }
