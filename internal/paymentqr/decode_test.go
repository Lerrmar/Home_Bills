package paymentqr

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestDecodeMultiplePNG(t *testing.T) {
	payloads := []string{"ST00012|Name=Test|PersAcc=0001|Sum=0", "https://example.invalid/demo"}
	im := image.NewRGBA(image.Rect(0, 0, 800, 400))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for i, p := range payloads {
		m, e := qrcode.NewQRCodeWriter().Encode(p, gozxing.BarcodeFormat_QR_CODE, 320, 320, nil)
		if e != nil {
			t.Fatal(e)
		}
		for y := 0; y < m.GetHeight(); y++ {
			for x := 0; x < m.GetWidth(); x++ {
				if m.Get(x, y) {
					im.Set(x+20+i*400, y+20, color.Black)
				}
			}
		}
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	got, e := DecodePNG(base64.StdEncoding.EncodeToString(buf.Bytes()))
	if e != nil || len(got) != 2 {
		t.Fatalf("expected two codes, got %d: %v", len(got), e)
	}
	for _, p := range payloads {
		found := false
		for _, g := range got {
			found = found || g == p
		}
		if !found {
			t.Fatal("missing synthetic payload")
		}
	}
	if _, e := DecodePNG("not base64"); e == nil {
		t.Fatal("invalid image accepted")
	}
}

func TestRenderOriginalUnicodePayload(t *testing.T) {
	raw := "ST00012|Name=Тестовый получатель|PersAcc=000001|PaymPeriod=012025|Sum=12345|PayerAddress=г. Примерск"
	encoded, e := Render(raw)
	if e != nil {
		t.Fatal(e)
	}
	got, e := DecodePNG(encoded)
	if e != nil || len(got) != 1 || got[0] != raw {
		t.Fatal("roundtrip", e)
	}
	if _, e = Render("https://example.invalid/"); e == nil {
		t.Fatal("URL rendered")
	}
}
