//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) Screen() (platform.Screen, bool) { return nil, false }
