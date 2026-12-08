package commissioning

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(1, 1, color.Black)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalizeSignatureImageRejectsOversizedPayload(t *testing.T) {
	raw := make([]byte, maxSignatureBytes+1)
	if _, err := normalizeSignatureImage(raw); err == nil {
		t.Fatal("payload lebih dari 2 MB harus ditolak")
	}
}

func TestNormalizeSignatureImageRejectsOversizedDimensions(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2500, 2500))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := normalizeSignatureImage(buf.Bytes()); err == nil {
		t.Fatal("gambar dengan piksel terlalu besar harus ditolak")
	}
}

func TestNormalizeSignatureImage(t *testing.T) {
	got, err := normalizeSignatureImage(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte("\x89PNG")) {
		t.Fatal("hasil bukan PNG")
	}
	if _, err := normalizeSignatureImage([]byte("bukan gambar")); err == nil {
		t.Fatal("teks harus ditolak")
	}
}
