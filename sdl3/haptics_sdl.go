//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) Haptics() (platform.Haptics, bool) { return a.sdlHapticsAccessor() }
