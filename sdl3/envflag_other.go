//go:build !android

package sdl3

import "os"

func envGet(name string) string { return os.Getenv(name) }
