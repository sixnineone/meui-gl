//go:build !android

package window

import "os"

func envGet(name string) string { return os.Getenv(name) }
