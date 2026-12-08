package commissioning

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
)

const (
	maxSignatureBytes  = 2 << 20
	maxSignaturePixels = 4_000_000
)

func normalizeSignatureImage(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("gambar tanda tangan kosong")
	}
	if len(raw) > maxSignatureBytes {
		return nil, errors.New("gambar tanda tangan maksimal 2 MB")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("berkas tanda tangan bukan gambar PNG/JPEG yang valid")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxSignaturePixels {
		return nil, errors.New("dimensi gambar tanda tangan terlalu besar")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("berkas tanda tangan bukan gambar PNG/JPEG yang valid")
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	if out.Len() > maxSignatureBytes {
		return nil, errors.New("gambar tanda tangan setelah diproses melebihi 2 MB")
	}
	return out.Bytes(), nil
}
