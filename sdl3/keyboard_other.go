//go:build !android

package sdl3

// No on-screen keyboard on a desktop, so no hook is installed and Insets.Keyboard
// stays zero. The file exists so the ABSENCE is explicit rather than something a
// reader has to infer from a build tag — the hook being nil is the whole mechanism.
