package sdl3

import (
	"fmt"
	"os"
	"time"

	"github.com/sixnineone/meui/graphics"
	"github.com/sixnineone/meui/platform"
)

// traceTextInput appends a line to a trace file when MEUI_EVENT_DEBUG
// is on. Go's log stream does not reach logcat on Android in this
// stack, so the file is the reliable channel when diagnosing the
// soft-keyboard handoff on a device/emulator. The app-private data
// dir is tried first (no storage permission needed); the working
// directory is the fallback; /sdcard is last.
func traceTextInput(active bool, area graphics.Rect, cached bool, focusType string) {
	if envGet("MEUI_EVENT_DEBUG") == "" {
		return
	}
	var path string
	if ref, err := platform.AppDataDir("meui-trace"); err == nil && ref.DisplayPath() != "" {
		path = ref.DisplayPath() + "/meui-trace.txt"
	} else {
		path = "meui-trace.txt"
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		f, err = os.OpenFile("/sdcard/meui-trace.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
	}
	defer f.Close()
	fmt.Fprintf(f, "%s syncTextInput active=%v area=%v cached=%v focus=%s\n",
		time.Now().Format("15:04:05.000"), active, area, cached, focusType)
}
