package paymentqr

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// Render reproduces the decoded payload verbatim, not a payment assembled from
// recognized fields. The round-trip is checked before returning any image.
func Render(raw string) (string, error) {
	if !strings.HasPrefix(raw, "ST00012|") || len(raw) > MaxPayload {
		return "", errors.New("unsupported payload")
	}
	m, e := qrcode.NewQRCodeWriter().Encode(raw, gozxing.BarcodeFormat_QR_CODE, 600, 600, map[gozxing.EncodeHintType]interface{}{gozxing.EncodeHintType_CHARACTER_SET: "UTF-8", gozxing.EncodeHintType_MARGIN: 4})
	if e != nil {
		return "", e
	}
	im := image.NewGray(image.Rect(0, 0, m.GetWidth(), m.GetHeight()))
	for y := 0; y < m.GetHeight(); y++ {
		for x := 0; x < m.GetWidth(); x++ {
			if !m.Get(x, y) {
				im.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	bitmap, e := gozxing.NewBinaryBitmapFromImage(im)
	if e != nil {
		return "", e
	}
	result, e := qrcode.NewQRCodeReader().Decode(bitmap, nil)
	if e != nil || result.GetText() != raw {
		return "", errors.New("QR roundtrip failed")
	}
	var b bytes.Buffer
	if e = png.Encode(&b, im); e != nil {
		return "", e
	}
	return base64.StdEncoding.EncodeToString(b.Bytes()), nil
}
