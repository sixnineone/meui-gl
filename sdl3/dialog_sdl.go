package sdl3

// Native file dialogs over SDL3, installed into the seam with
// platform.SetDialogRunner.
//
// SDL's file dialog is ASYNCHRONOUS: SDL_ShowOpenFileDialog returns immediately
// and the answer arrives later through a callback. The header says so
// explicitly — "the callback may be invoked from the same thread or from a
// different one, depending on the OS's constraints" — and on Linux the dialog
// goes through the XDG desktop portal over D-Bus, so the answer is not ready
// when the call returns.
//
// The seam's RunModal is synchronous, so the bridge is a nested pump loop: pump
// the SDL event queue until the callback fires. Pumping is not optional. SDL's
// portal backend delivers the reply as an event, so a plain block would wait for
// something that can never arrive.
//
// Two hazards are handled deliberately:
//
//   - The callback may run on another thread, so the result crosses a BUFFERED
//     CHANNEL rather than a shared variable. A second invocation would block on
//     a full channel, so the send is non-blocking.
//   - A backend that never answers must not freeze the app, so the loop is
//     bounded. The bound is generous (a user may browse for a while) and the
//     timeout reports "cancelled", which is the same answer as a real cancel.

import (
	"log"
	"runtime"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/sixnineone/meui/platform"
	mobilegles "github.com/sixnineone/meui-render-gl"
)

// dialogTimeout bounds the wait for an answer. It is a variable so a test can
// shorten it.
//
// Two minutes, not the five it started at, because SDL's Linux helper CAN hang
// forever: zenity is spawned, its window never becomes usable in a Wayland
// session, and SDL then waits for a process that will never exit. That was
// observed here — four orphaned zenity processes, unmoved by SIGTERM. A blocked
// RunModal blocks the caller, so the bound is the only thing standing between a
// broken helper and an app that never comes back. Two minutes is still longer
// than anyone browses a file picker.
var dialogTimeout = 2 * time.Minute

var (
	SDL_ShowOpenFileDialog func(callback, userdata uintptr, window unsafe.Pointer,
		filters uintptr, nfilters int32, defaultLocation uintptr, allowMany bool)
	SDL_ShowSaveFileDialog func(callback, userdata uintptr, window unsafe.Pointer,
		filters uintptr, nfilters int32, defaultLocation uintptr)
)

// sdlDialogFilter mirrors SDL_DialogFileFilter { const char *name; const char
// *pattern; }. SDL requires the array AND the strings to stay valid until the
// callback runs, so the caller keeps them alive for the whole wait.
type sdlDialogFilter struct {
	name    uintptr
	pattern uintptr
}

// buildFilters turns bare extensions into SDL's filter list. SDL wants one
// entry with a semicolon-separated pattern ("*.png;*.jpg"), so the seam's
// []string{"png","jpg"} becomes a single "Files" entry. No extensions means no
// filters, which SDL reads as "all files".
//
// The returned release func must be called only AFTER the callback has run.
func buildFilters(exts []string) (ptr uintptr, count int32, release func()) {
	if len(exts) == 0 {
		return 0, 0, func() {}
	}
	var keep [][]byte
	name := append([]byte("Files"), 0)
	keep = append(keep, name)

	pattern := make([]byte, 0, 8*len(exts))
	for i, e := range exts {
		if i > 0 {
			pattern = append(pattern, ';')
		}
		pattern = append(pattern, '*', '.')
		pattern = append(pattern, []byte(e)...)
	}
	pattern = append(pattern, 0)
	keep = append(keep, pattern)

	filters := []sdlDialogFilter{{
		name:    uintptr(unsafe.Pointer(&name[0])),
		pattern: uintptr(unsafe.Pointer(&pattern[0])),
	}}
	return uintptr(unsafe.Pointer(&filters[0])), int32(len(filters)), func() {
		// Keep the backing arrays reachable until here.
		runtime.KeepAlive(keep)
		runtime.KeepAlive(filters)
	}
}

// readFileList copies SDL's `const char * const *` answer: a NULL-terminated
// array of C strings. A NULL array means the user cancelled.
func readFileList(p uintptr) []string {
	if p == 0 {
		return nil
	}
	var out []string
	for i := 0; ; i++ {
		s := *(*uintptr)(unsafe.Pointer(p + uintptr(i)*unsafe.Sizeof(uintptr(0))))
		if s == 0 {
			break
		}
		out = append(out, cString(s))
	}
	return out
}

// runDialog is the seam's DialogRunner.
func runDialog(req platform.DialogRequest) ([]platform.FileRef, bool) {
	if loadSDLPlatform() != nil || SDL_ShowOpenFileDialog == nil {
		return nil, false
	}
	// SDL: "This function should be called only from the main thread."
	if !platform.OnUIThread() {
		log.Printf("[sdl3] file dialog requested off the UI thread; SDL requires the main thread")
	}
	win := mobilegles.PrimarySDLWindowPointer()
	if win == nil {
		// Without a window there is no event loop to pump and nothing to
		// parent the dialog to (required on mobile), so there is no dialog.
		return nil, false
	}

	// Buffered: the callback may run on another thread, and must never block.
	answer := make(chan []string, 1)
	cb := purego.NewCallback(func(_ uintptr, filelist uintptr, _ int32) {
		paths := readFileList(filelist)
		select {
		case answer <- paths:
		default: // a second invocation is dropped rather than blocking
		}
	})

	filters, nfilters, release := buildFilters(req.Extensions)
	defer release()

	var locPtr uintptr
	var locKeep []byte
	if req.InitialDirectory != "" {
		locKeep = append([]byte(req.InitialDirectory), 0)
		locPtr = uintptr(unsafe.Pointer(&locKeep[0]))
	}

	// SDL_ShowOpenFileDialog returns void, so a refusal is only visible as an
	// error string. Clear BEFORE the call, then read: clearing afterwards would
	// erase exactly the message we want.
	if SDL_ClearError != nil {
		SDL_ClearError()
	}
	if req.Save {
		SDL_ShowSaveFileDialog(cb, 0, win, filters, nfilters, locPtr)
	} else {
		SDL_ShowOpenFileDialog(cb, 0, win, filters, nfilters, locPtr, req.AllowMany)
	}
	runtime.KeepAlive(locKeep)
	if err := sdlError(); err != "" {
		log.Printf("[sdl3] file dialog: SDL reported %q", err)
	}

	deadline := time.Now().Add(dialogTimeout)
	for {
		select {
		case locations := <-answer:
			if len(locations) == 0 {
				return nil, false // cancelled
			}
			// TAG what SDL gave us: on desktop these are paths, and on Android they are
			// `content://` URIs (SDL_dialog.h says so). Tagging here, ONCE, is what keeps the rest of
			// the tree from parsing a location string to guess which it is — the guess this whole seam
			// exists to avoid.
			refs := make([]platform.FileRef, 0, len(locations))
			for _, loc := range locations {
				refs = append(refs, platform.RefFor(loc))
			}
			return refs, true
		default:
		}
		if time.Now().After(deadline) {
			log.Printf("[sdl3] file dialog did not answer within %v; reporting cancelled", dialogTimeout)
			return nil, false
		}
		// The answer arrives as an SDL event, so the queue must be pumped.
		mobilegles.PumpAll()
		time.Sleep(2 * time.Millisecond)
	}
}

// installDialogs points the seam at SDL's file dialogs.
func installDialogs() { platform.SetDialogRunner(runDialog) }
