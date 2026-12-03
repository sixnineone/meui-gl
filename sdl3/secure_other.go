//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) SecureStorage() (platform.SecureStorage, bool) { return nil, false }
