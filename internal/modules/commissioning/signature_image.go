package commissioning

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
)

const maxSignatureBytes = 2 << 20

func normalizeSignatureImage(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("gambar tanda tangan kosong")
	}
	if len(raw) > maxSignatureBytes {
		return nil, errors.New("gambar tanda tangan maksimal 2 MB")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("berkas tanda tangan bukan gambar PNG/JPEG yang valid")
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
