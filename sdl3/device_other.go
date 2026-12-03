//go:build !android

package sdl3

import (
	"os"
	"runtime"

	"github.com/sixnineone/meui/platform"
)

func deviceInfo() platform.DeviceInfo {
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	return platform.DeviceInfo{
		OSName:    runtime.GOOS,
		OSVersion: runtime.GOOS + "/" + runtime.GOARCH,
		Locale:    locale,
	}
}
