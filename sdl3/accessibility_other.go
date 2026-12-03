//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) Accessibility() (platform.Accessibility, bool) { return nil, false }
