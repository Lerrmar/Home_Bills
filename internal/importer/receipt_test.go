package importer

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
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

func TestReadReceiptStablePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.png")
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 10, 10))); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, b.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	got, mime, e := ReadReceipt(context.Background(), path)
	if e != nil || mime != "image/png" || !bytes.Equal(got, b.Bytes()) {
		t.Fatal(mime, e)
	}
	link := filepath.Join(t.TempDir(), "link")
	if e = os.Symlink(dir, link); e != nil {
		t.Skip("directory symlinks unavailable", e)
	}
	if _, _, e = ReadReceipt(context.Background(), filepath.Join(link, "sample.png")); e == nil {
		t.Fatal("receipt through linked parent accepted")
	}
}
