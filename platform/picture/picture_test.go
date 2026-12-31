package picture

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestCover(t *testing.T) {
	for _, c := range []struct{ w, h, toW, toH, wantW, wantH int }{
		{1600, 900, 1280, 360, 1280, 360}, // wider than asked: the middle of it
		{100, 1000, 256, 256, 100, 100},   // never made larger
		{640, 100, 1280, 360, 355, 100},
		{1, 1, 1280, 360, 1, 1},
	} {
		var raw bytes.Buffer
		if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, c.w, c.h))); err != nil {
			t.Fatal(err)
		}
		out, err := Cover(raw.Bytes(), c.toW, c.toH)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if got, kind, err := image.DecodeConfig(bytes.NewReader(out)); err != nil || kind != "jpeg" || got.Width != c.wantW || got.Height != c.wantH {
			t.Errorf("%+v: %v %s %v", c, got, kind, err)
		}
	}
	if _, err := Cover([]byte("<svg/>"), 1, 1); err != ErrNotAnImage {
		t.Errorf("no image: %v", err)
	}
}
