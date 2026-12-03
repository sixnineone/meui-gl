package sdl3

import "github.com/sixnineone/meui/platform"

func (a *App) DeviceInfo() platform.DeviceInfo { return deviceInfo() }
