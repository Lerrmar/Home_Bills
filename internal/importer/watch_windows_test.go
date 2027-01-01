//go:build windows

package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWatchWindowsDeniesWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "file.pdf")
	if e := os.WriteFile(p, []byte("example"), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := openStable(p)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if w, e := os.OpenFile(p, os.O_WRONLY, 0); e == nil {
		w.Close()
		t.Fatal("writer accepted")
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	w, e := os.OpenFile(p, os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if r, e := openStable(p); e == nil {
		r.Close()
		t.Fatal("active writer not detected")
	}
}

func TestReadReceiptWindowsDeniesActiveWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "receipt.pdf")
	if e := os.WriteFile(p, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := os.OpenFile(p, os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, _, e = ReadReceipt(context.Background(), p); !errors.Is(e, ErrChanging) {
		t.Fatal(e)
	}
}
