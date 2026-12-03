//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) Audio() (platform.Audio, bool) { return nil, false }
