package importer

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestReceiptFormats(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 50, 50))
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	if m, e := CheckReceipt("demo.png", b.Bytes()); e != nil || m != "image/png" {
		t.Fatal(m, e)
	}
	if _, e := CheckReceipt("demo.jpg", b.Bytes()); e == nil {
		t.Fatal("type mismatch")
	}
	b.Reset()
	if err := jpeg.Encode(&b, im, nil); err != nil {
		t.Fatal(err)
	}
	if m, e := CheckReceipt("demo.jpeg", b.Bytes()); e != nil || m != "image/jpeg" {
		t.Fatal(m, e)
	}
	if _, e := CheckReceipt("demo.exe", b.Bytes()); e == nil {
		t.Fatal("unsupported")
	}
	if _, e := CheckReceipt("broken.pdf", []byte("not pdf")); e == nil {
		t.Fatal("invalid")
	}
}
