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
	"slices"
	"strings"
)

// maxPixels bounds what decoding allocates; a small file can claim any size.
const maxPixels = 1 << 24

var imageMIME = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}

// checkImage returns the content type of data if it is the image its name says
// and nothing else, and the image without what it tells about its maker. Images
// skip the scanner, so an archive must not hide in one.
func checkImage(filename string, data []byte) (contentType string, clean []byte, ok bool) {
	want := imageMIME[strings.ToLower(path.Ext(filename))]
	if want == "" || http.DetectContentType(data) != want {
		return "", nil, false
	}
	// ErrInsecurePath still means that it is an archive.
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil || errors.Is(err, zip.ErrInsecurePath) {
		return "", nil, false
	}
	if want == "image/webp" {
		// ponytail: no WebP decoder in stdlib, only the container is checked;
		// decode with golang.org/x/image/webp if WebP gets abused.
		clean, ok = cleanWebP(data)
		return want, clean, ok
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(c.Width)*int64(c.Height) > maxPixels {
		return "", nil, false
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return "", nil, false
	}
	if want == "image/png" {
		clean, ok = cleanPNG(data)
	} else {
		clean, ok = cleanJPEG(data)
	}
	return want, clean, ok
}

// The three below copy the parts that make the picture and leave out the rest: where and when a
// photo was taken, with what, by whom. The pixels are not encoded again, so nothing gets worse.
// shortcut: only a JPEG keeps its orientation, do the same for PNG and WebP if pictures lie on their side.

func cleanJPEG(data []byte) ([]byte, bool) {
	out := append(make([]byte, 0, len(data)), data[:2]...)
	for i := 2; i+1 < len(data); {
		marker := data[i+1]
		switch {
		case data[i] != 0xff || marker == 0xff: // decoders skip these too
			i++
			continue
		case marker == 0xd9:
			return append(out, 0xff, 0xd9), true // phones put more pictures behind the end
		case marker == 0 || marker == 1 || marker >= 0xd0 && marker <= 0xd8:
			i += 2
			continue
		case i+4 > len(data):
			return nil, false
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:]))
		if end < i+4 || end > len(data) {
			return nil, false
		}
		body := data[i+4 : end]
		if marker == 0xda { // the pixels follow, up to the next marker
			for end+1 < len(data) && (data[end] != 0xff || data[end+1] == 0 || data[end+1] >= 0xd0 && data[end+1] <= 0xd7) {
				end++
			}
		}
		app := marker >= 0xe0 && marker <= 0xef
		switch {
		case marker == 0xe1:
			if o := orientation(body); o > 1 {
				out = append(out, "\xff\xe1\x00\x22Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00"...)
				out = append(out, byte(o), 0, 0, 0, 0, 0, 0)
			}
		case !app && marker != 0xfe, marker == 0xe0, marker == 0xee, // JFIF and Adobe say how to read the colours
			marker == 0xe2 && bytes.HasPrefix(body, []byte("ICC_PROFILE\x00")):
			out = append(out, data[i:end]...)
		}
		i = end
	}
	return nil, false
}

// orientation is how a photo is to be turned, 2 to 8, or 0 if its Exif block does not say.
func orientation(body []byte) uint16 {
	tiff, ok := bytes.CutPrefix(body, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.LittleEndian
	if tiff[0] == 'M' {
		order = binary.BigEndian
	}
	at := int64(order.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 0
	}
	entries := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == 0x0112 {
			if o := order.Uint16(entries[8:]); o >= 2 && o <= 8 {
				return o
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}

// pngParts are the optional chunks that change how a PNG looks.
var pngParts = []string{"tRNS", "gAMA", "cHRM", "sRGB", "iCCP", "cICP", "sBIT", "bKGD", "pHYs", "acTL", "fcTL", "fdAT"}

func cleanPNG(data []byte) ([]byte, bool) {
	out := append(make([]byte, 0, len(data)), data[:8]...)
	for rest := data[8:]; len(rest) >= 12; {
		size := int64(binary.BigEndian.Uint32(rest)) + 12
		if size > int64(len(rest)) {
			return nil, false
		}
		kind := string(rest[4:8])
		if kind[0] >= 'A' && kind[0] <= 'Z' || slices.Contains(pngParts, kind) { // a capital: cannot do without
			out = append(out, rest[:size]...)
		}
		if kind == "IEND" {
			return out, true
		}
		rest = rest[size:]
	}
	return nil, false
}

func cleanWebP(data []byte) ([]byte, bool) {
	if len(data) < 12 || int64(binary.LittleEndian.Uint32(data[4:8]))+8 != int64(len(data)) {
		return nil, false
	}
	out := append(make([]byte, 0, len(data)), data[:12]...)
	for rest := data[12:]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil, false
		}
		size := int64(binary.LittleEndian.Uint32(rest[4:]))
		size += 8 + size%2
		if size > int64(len(rest)) {
			return nil, false
		}
		switch kind := string(rest[:4]); kind {
		case "VP8X":
			at := len(out)
			out = append(out, rest[:size]...)
			if size > 8 {
				out[at+8] &^= 0x08 | 0x04 // it has no Exif and no XMP any more
			}
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", "ICCP":
			out = append(out, rest[:size]...)
		}
		rest = rest[size:]
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, true
}
