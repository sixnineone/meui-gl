//go:build visual

package sdl3

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/sixnineone/meui/platform"
)

// TestFileDialogShowsAndCancels is the end-to-end check for the dialog path: it
// asks for a REAL OS dialog, dismisses it, and requires RunModal to come back
// cancelled WELL BEFORE the timeout.
//
// That "well before" is the assertion that matters. Returning false proves
// nothing on its own — the no-backend path and the timeout path both return
// false. Returning quickly, after the dialog was actually taken down, is only
// possible if SDL showed the dialog, the callback fired on whichever thread SDL
// chose, and the nested pump loop noticed. Without the pump loop the answer
// would never be delivered and this test would sit until the deadline.
//
// Dismissal is the awkward part, and it is why the zenity driver is forced:
//
//   - The session here is WAYLAND (XDG_SESSION_TYPE=wayland), and xdotool is
//     X11-only, so it can neither see nor dismiss the dialog. That is what made
//     the first version of this test fail — the dialog had in fact appeared.
//   - There is no Wayland input tool (ydotool/wtype/dotool) to send Escape.
//   - The default portal driver's dialog belongs to the desktop shell, and a
//     test must not kill the user's shell.
//
// So the test forces SDL_FILE_DIALOG_DRIVER=zenity, which spawns a helper
// process that can be stopped. SDL reads the helper's exit as a cancel, which is
// exactly the path a user cancelling takes.
//
// Env-gated, because it puts a window on the user's screen.
func TestFileDialogShowsAndCancels(t *testing.T) {
	if os.Getenv("MEUI_DIALOG_E2E") != "1" {
		t.Skip("set MEUI_DIALOG_E2E=1 to show a real file dialog")
	}
	if _, err := exec.LookPath("zenity"); err != nil {
		t.Skip("zenity is not installed, so the dialog cannot be dismissed")
	}
	t.Setenv("SDL_FILE_DIALOG_DRIVER", "zenity")

	if _, err := NewWindowSized("dialog-e2e", 320, 240); err != nil {
		t.Skipf("no window to parent the dialog: %v", err)
	}
	installDialogs()
	t.Cleanup(func() { platform.SetDialogRunner(nil) })

	// Shorten the bound so a failure is quick; the success path must beat it.
	old := dialogTimeout
	dialogTimeout = 25 * time.Second
	t.Cleanup(func() { dialogTimeout = old })

	go func() {
		time.Sleep(5 * time.Second) // let the dialog come up
		// SIGKILL, not SIGTERM: zenity sits in a GTK main loop and does not die
		// on SIGTERM in this session (verified — four orphans had to be killed
		// with -9). SDL reads the helper's exit as a cancel.
		_ = exec.Command("pkill", "-9", "-x", "zenity").Run()
	}()

	d := platform.NewOpenDialog()
	d.SetTitle("meui dialog e2e")
	d.SetCanChooseFiles(true)

	start := time.Now()
	ok := d.RunModal()
	elapsed := time.Since(start)

	if ok {
		t.Fatalf("RunModal reported a selection (%v) but nothing was chosen", d.Paths())
	}
	if elapsed >= dialogTimeout {
		t.Fatalf("RunModal only returned after the %v timeout, so the dialog never "+
			"answered — either it did not appear, or the callback was not pumped", dialogTimeout)
	}
	t.Logf("dialog appeared and was dismissed after %v — SDL's callback fired and the "+
		"nested pump loop noticed it", elapsed)
}
