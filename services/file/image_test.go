package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

const secret = "GPS 6.2088S 106.8456E"

// segment is one part of a JPEG header.
func segment(marker byte, body string) string {
	return "\xff" + string([]byte{marker}) + string(binary.BigEndian.AppendUint16(nil, uint16(len(body)+2))) + body
}

// exif is a block with an orientation, and a secret behind it.
func exif(order binary.AppendByteOrder, orientation uint16) string {
	b := []byte("II*\x00\x08\x00\x00\x00")
	if order == binary.AppendByteOrder(binary.BigEndian) {
		b = []byte("MM\x00*\x00\x00\x00\x08")
	}
	b = order.AppendUint16(b, 1)
	b = order.AppendUint16(b, 0x0112)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = order.AppendUint16(b, orientation)
	return "Exif\x00\x00" + string(b) + "\x00\x00\x00\x00\x00\x00" + secret
}

func chunk(kind, body string) string {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	b = append(b, kind+body...)
	return string(binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(kind+body))))
}

func riff(chunks string) string {
	return "RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(chunks)+4))) + "WEBP" + chunks
}

// A photo says where and with what it was taken; everybody can open the published file.
func TestImagesLoseTheirMetadata(t *testing.T) {
	m := image.NewGray(image.Rect(0, 0, 40, 30))
	for i := range m.Pix {
		m.Pix[i] = byte(i * 7)
	}
	var j, p bytes.Buffer
	if err := jpeg.Encode(&j, m, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&p, m); err != nil {
		t.Fatal(err)
	}
	plainJPEG, plainPNG := j.String(), p.String()
	const head = 8 + 25 // signature and IHDR
	icc := segment(0xe2, "ICC_PROFILE\x00\x01\x01colours")
	const vp8x, vp8 = "VP8X\x0a\x00\x00\x00", "VP8 \x04\x00\x00\x00abcd"
	padded := secret + "\x00" // 21 bytes and one of padding
	turned := func(o byte) string {
		return segment(0xe1, "Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00"+string([]byte{o})+"\x00\x00\x00\x00\x00\x00")
	}

	for name, c := range map[string]struct{ file, data, want string }{
		"plain jpeg": {"a.jpg", plainJPEG, plainJPEG},
		"plain png":  {"a.png", plainPNG, plainPNG},
		"jpeg": {"a.jpg", plainJPEG[:2] + segment(0xe1, exif(binary.LittleEndian, 1)) + segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+secret) +
			icc + segment(0xe2, "MPF\x00"+secret) + segment(0xed, secret) + segment(0xfe, secret) + plainJPEG[2:],
			plainJPEG[:2] + icc + plainJPEG[2:]},
		"second picture behind a jpeg": {"a.jpg", plainJPEG + plainJPEG[:2] + segment(0xe1, exif(binary.LittleEndian, 1)) + plainJPEG[2:], plainJPEG},
		// Without it a photo would lie on its side.
		"turned jpeg":     {"a.jpg", plainJPEG[:2] + segment(0xe1, exif(binary.LittleEndian, 6)) + plainJPEG[2:], plainJPEG[:2] + turned(6) + plainJPEG[2:]},
		"turned, MM jpeg": {"a.jpg", plainJPEG[:2] + segment(0xe1, exif(binary.BigEndian, 8)) + plainJPEG[2:], plainJPEG[:2] + turned(8) + plainJPEG[2:]},
		"broken exif":     {"a.jpg", plainJPEG[:2] + segment(0xe1, "Exif\x00\x00II*\x00\xff\xff\xff\xff") + plainJPEG[2:], plainJPEG},
		"png": {"a.png", plainPNG[:head] + chunk("gAMA", "\x00\x00\xb1\x8f") + chunk("tEXt", "Comment\x00"+secret) + chunk("iTXt", secret) +
			chunk("eXIf", secret) + chunk("tIME", "1234567") + plainPNG[head:] + secret,
			plainPNG[:head] + chunk("gAMA", "\x00\x00\xb1\x8f") + plainPNG[head:]},
		"webp": {"a.webp", riff(vp8x + "\x2c\x00\x00\x00\x00\x00\x00\x00\x00\x00" + vp8 + "EXIF\x15\x00\x00\x00" + padded + "XMP \x15\x00\x00\x00" + padded),
			riff(vp8x + "\x20\x00\x00\x00\x00\x00\x00\x00\x00\x00" + vp8)},
		"webp with a wrong chunk": {"a.webp", riff("VP8 \xff\xff\xff\xffabcd"), ""},
	} {
		_, got, ok := checkImage(c.file, []byte(c.data))
		if ok != (c.want != "") || string(got) != c.want {
			t.Errorf("%s = %v, %d bytes, want %d", name, ok, len(got), len(c.want))
		}
		if strings.Contains(string(got), secret) {
			t.Errorf("%s keeps the secret", name)
		}
	}
}
