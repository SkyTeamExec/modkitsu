package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/jpeg" // register the decoders
	_ "image/png"
	"net/http"
	"path"
	"strings"
)

// maxPixels bounds what decoding allocates; a small file can claim any size.
const maxPixels = 1 << 24

var imageMIME = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}

// checkImage returns the content type of data if it is the image its name says
// and nothing else. Images skip the scanner, so an archive must not hide in one.
func checkImage(filename string, data []byte) (string, bool) {
	want := imageMIME[strings.ToLower(path.Ext(filename))]
	if want == "" || http.DetectContentType(data) != want {
		return "", false
	}
	// ErrInsecurePath still means that it is an archive.
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil || errors.Is(err, zip.ErrInsecurePath) {
		return "", false
	}
	if want == "image/webp" {
		// ponytail: no WebP decoder in stdlib, only the container length is checked;
		// decode with golang.org/x/image/webp if WebP gets abused.
		return want, len(data) >= 12 && int64(binary.LittleEndian.Uint32(data[4:8]))+8 == int64(len(data))
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(c.Width)*int64(c.Height) > maxPixels {
		return "", false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return want, err == nil
}
