package sdl3

import (
	"fmt"
	"os"
	"time"

	"github.com/sixnineone/meui/graphics"
)

// traceTextInput appends a line to /sdcard/meui-trace.txt when
// MEUI_EVENT_DEBUG is on. Go's log stream does not reach logcat on
// Android in this stack, so the file is the reliable channel when
// diagnosing the soft-keyboard handoff on a device/emulator.
func traceTextInput(active bool, area graphics.Rect, cached bool) {
	if envGet("MEUI_EVENT_DEBUG") == "" {
		return
	}
	f, err := os.OpenFile("/sdcard/meui-trace.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s syncTextInput active=%v area=%v cached=%v\n",
		time.Now().Format("15:04:05.000"), active, area, cached)
}
