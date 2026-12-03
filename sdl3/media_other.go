//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) Media() (platform.Media, bool) { return nil, false }
