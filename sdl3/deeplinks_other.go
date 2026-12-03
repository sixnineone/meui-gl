//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) DeepLinks() (platform.DeepLinks, bool) { return nil, false }
