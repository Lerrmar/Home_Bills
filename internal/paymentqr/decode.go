package paymentqr

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"

	"github.com/makiuchi-d/gozxing"
	multiqr "github.com/makiuchi-d/gozxing/multi/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const maxPixels = 16000000
const maxEncoded = 32 * 1024 * 1024
const MaxCodes = 32
const MaxPayload = 8192

// DecodePNG decodes a bounded locally rendered PNG. Multiple QR codes are retained;
// URLs are only data, never visited. No images are persisted.
func DecodePNG(encoded string) (out []string, err error) {
	defer func() {
		if recover() != nil {
			out = nil
			err = errors.New("QR decoder failure")
		}
	}()
	if len(encoded) > maxEncoded {
		return nil, errors.New("image too large")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, errors.New("image dimensions exceed limit")
	}
	im, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return DecodeImage(im), nil
}
func DecodeImage(im image.Image) (out []string) {
	out = []string{}
	seen := map[string]bool{}
	add := func(r *gozxing.Result) {
		if r == nil {
			return
		}
		t := r.GetText()
		if len(t) > 0 && len(t) <= MaxPayload && !seen[t] && len(out) < MaxCodes {
			seen[t] = true
			out = append(out, t)
		}
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	scan := func(part image.Image) {
		bitmap, e := gozxing.NewBinaryBitmapFromImage(part)
		if e != nil {
			return
		}
		result, e := multiqr.NewQRCodeMultiReader().DecodeMultiple(bitmap, hints)
		if e == nil {
			for _, r := range result {
				add(r)
			}
		}
		if len(result) == 0 {
			r, e := qrcode.NewQRCodeReader().Decode(bitmap, hints)
			if e == nil {
				add(r)
			}
		}
	}
	scan(im)
	// Overlapping quadrants improve detection on dense, long forms.
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > 800 || h > 800 {
		if sub, ok := im.(interface {
			SubImage(image.Rectangle) image.Image
		}); ok {
			// Target the left header area on long documents; a small QR is
			// easily lost among the dense rows of a tall page.
			scan(sub.SubImage(image.Rect(b.Min.X, b.Min.Y+h/35, b.Min.X+w*3/10, b.Min.Y+h*4/25).Intersect(b)))
			for yi := 0; yi < 2; yi++ {
				for xi := 0; xi < 2; xi++ {
					x0 := b.Min.X + xi*w*2/5
					y0 := b.Min.Y + yi*h*2/5
					x1 := x0 + w*3/5
					y1 := y0 + h*3/5
					scan(sub.SubImage(image.Rect(x0, y0, x1, y1).Intersect(b)))
				}
			}
		}
	}
	return out
}
