// Package picture makes what people upload into small pictures that are safe to show.
package picture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // register the decoders
	"image/jpeg"
	_ "image/png"
)

const (
	MaxBytes  = 1 << 20
	maxPixels = 1 << 22 // bounds what decoding allocates; a small file can claim any size
)

// ErrNotAnImage is for the person who sent it.
var ErrNotAnImage = errors.New("not a PNG, JPEG or GIF of at most 4 megapixels")

// Cover cuts the middle out of an image in the shape of width to height, and scales it down to
// that at most. Coding it anew drops everything else a file can carry, such as where a photo was
// taken. The answer is a JPEG.
func Cover(raw []byte, width, height int) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > maxPixels {
		return nil, ErrNotAnImage
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrNotAnImage
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w*height > h*width {
		w = max(h*width/height, 1)
	} else {
		h = max(w*height/width, 1)
	}
	left, top := b.Min.X+(b.Dx()-w)/2, b.Min.Y+(b.Dy()-h)/2
	if w < width {
		width, height = w, h
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			// The mean of the pixels that fall into this one, on white where they are transparent.
			var r, g, bl, n uint64
			for sy := top + y*h/height; sy < max(top+(y+1)*h/height, top+y*h/height+1); sy++ {
				for sx := left + x*w/width; sx < max(left+(x+1)*w/width, left+x*w/width+1); sx++ {
					pr, pg, pb, pa := src.At(sx, sy).RGBA()
					white := uint64(0xffff - pa)
					r, g, bl, n = r+uint64(pr)+white, g+uint64(pg)+white, bl+uint64(pb)+white, n+1
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 255})
		}
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}
