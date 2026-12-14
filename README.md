# meui-gl

The SDL3 + OpenGL application adapter for MeUI on desktop, Android and iOS.

```go
import "github.com/sixnineone/meui-gl/sdl3"
```

It owns the platform window, frame loop and input pump, implements MeUI's
`platform` seam, and wires the GL renderer from `meui-render-gl` through
`meui-render`.

Current release: **v0.5.40**.

- `sdl3/` — application-facing adapter (`meui.App` integration)
- `window/` — lower-level window shim
- Android Java/JNI services live in
  [`meui-android`](https://github.com/sixnineone/meui-android)
- SDL window/input/lifecycle lives in
  [`meui-sdl`](https://github.com/sixnineone/meui-sdl)

## Build

```sh
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go test ./...
```

Desktop builds are cgo-free. iOS builds use cgo (`CGO_ENABLED=1 GOOS=ios`) and
are compiled into the Xcode host in
[`meui-ios`](https://github.com/sixnineone/meui-ios). The windowed tests need
SDL3, a display and a GL driver.

A GL 3.3+ context automatically uses the generated GLSL programs. Older GL
2.1/GLES 2.0 contexts use the legacy shader fallback.

Touch input syncs the soft keyboard after synthesized mouse events
(`OnSyntheticMouse` hook), fitted viewports paint without inset
double-counting, and the touch recognizer uses least-squares velocity
with frame-clock flings (shared semantics with core `gestures.go`).

The composite loop is paced to 60 fps by default so an idle window does not
busy-loop. `MEUI_FPS=120` raises the target; `MEUI_FPS=0` disables pacing. The
pacer only sleeps the remainder of a frame, so a vsynced backend is not
double-throttled.

## SDL3 GPU alternative

For Metal, D3D12 and Vulkan, use
[`meui-render-sdlgpu`](https://github.com/sixnineone/meui-render-sdlgpu). It
shares `meui-sdl` for window/input and its own `graphics.Device` Canvas
renderer.

MIT — see `LICENSE`. Dependency notices are in `LICENSES/`.
