package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveUpdateWindows(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, "installer.part")
	dest := filepath.Join(dir, "installer.exe")
	if e := os.WriteFile(temp, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(dest, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := saveUpdate(context.Background(), temp, dest); e == nil {
		t.Fatal("overwritten")
	}
	if b, e := os.ReadFile(dest); e != nil || string(b) != "existing" {
		t.Fatal("target changed")
	}
	if e := os.Remove(dest); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := saveUpdate(ctx, temp, dest); e == nil {
		t.Fatal("published after cancel")
	}
	if e := saveUpdate(context.Background(), temp, dest); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(dest); e != nil || string(b) != "synthetic" {
		t.Fatal("target differs")
	}
}
