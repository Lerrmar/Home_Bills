package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func TestBackupContextCancelsWhileWaiting(t *testing.T) {
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := New(db)
	path := filepath.Join(t.TempDir(), "cancelled.homebills")
	svc.watchMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err = BackupContext(ctx, svc, path)
	svc.watchMu.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup: %v", err)
	}
	if err = svc.Backup(path); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
