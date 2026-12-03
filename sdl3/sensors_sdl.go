//go:build !android

package sdl3

import "github.com/sixnineone/meui/platform"

// Sensors uses SDL's portable accelerometer/gyroscope surface on desktop. Android
// has its own SensorManager bridge in sensors_android.go, which also covers the
// magnetometer, step counter and barometer that SDL does not expose.
func (a *App) Sensors() (platform.Sensors, bool) { return a.sdlSensors() }
