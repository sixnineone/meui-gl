# meui-gl

The SDL3 + OpenGL adapter that hosts [MeUI](https://github.com/sixnineone/meui) windows
on the desktop. It owns the platform window, the frame loop and the input pump, and it
implements MeUI's `platform` seam.

```go
import "github.com/sixnineone/meui-gl/sdl3"
```

`window/` is the lower-level window shim; `sdl3/` is the adapter an application uses
with `meui.App`. It also carries the Android JNI surface used by the mobile host.

## Build

```sh
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go test ./...
```

The windowed tests need a display and a GL driver.

## Licence

MIT — see `LICENSE`. Dependency notices are in `LICENSES/`.
