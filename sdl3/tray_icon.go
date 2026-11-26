//go:build linux && !android

package sdl3

import (
	"bytes"
	"image"
	"image/draw"

	// PNG decoding for SetIconPNG.
	_ "image/png"
)

// pngToARGB32 converts PNG bytes to the freedesktop ARGB32 pixel format (BGRA
// byte order on little-endian) and generates the sizes tray hosts commonly ask
// for, because a host that finds no pixmap near its own size draws nothing.
//
// Ported with the rest of the tray from meui/widgets/systemtray.go, where it had
// no other consumer.
func pngToARGB32(data []byte) ([]iconPixmap, error) {
	nrgba, err := decodePNGToNRGBA(data)
	if err != nil {
		return nil, err
	}
	origW := nrgba.Bounds().Dx()

	sizes := []int{origW}
	for _, s := range []int{22, 32, 48, 64} {
		if s != origW {
			sizes = append(sizes, s)
		}
	}

	out := make([]iconPixmap, 0, len(sizes))
	for _, s := range sizes {
		src := nrgba
		if s != origW {
			src = resizeNRGBA(nrgba, s, s)
		}
		out = append(out, iconPixmap{Width: int32(s), Height: int32(s), Data: nrgbaToBGRA(src)})
	}
	return out, nil
}

func decodePNGToNRGBA(data []byte) (*image.NRGBA, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if v, ok := img.(*image.NRGBA); ok {
		return v, nil
	}
	b := img.Bounds()
	nrgba := image.NewNRGBA(b)
	draw.Draw(nrgba, b, img, b.Min, draw.Src)
	return nrgba, nil
}

// nrgbaToBGRA reorders NRGBA bytes to BGRA (little-endian ARGB32).
func nrgbaToBGRA(src *image.NRGBA) []byte {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s := y*src.Stride + x*4
			d := (y*w + x) * 4
			pix[d+0], pix[d+1], pix[d+2], pix[d+3] = src.Pix[s+2], src.Pix[s+1], src.Pix[s+0], src.Pix[s+3]
		}
	}
	return pix
}

// resizeNRGBA scales with nearest-neighbour — adequate for a tray icon, and it
// keeps the tray free of an image-scaling dependency.
func resizeNRGBA(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	for dy := 0; dy < dstH; dy++ {
		for dx := 0; dx < dstW; dx++ {
			s := (dy*sh/dstH)*src.Stride + (dx*sw/dstW)*4
			d := dy*dst.Stride + dx*4
			copy(dst.Pix[d:d+4], src.Pix[s:s+4])
		}
	}
	return dst
}
