package storage

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func TestSettingsPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Preferences(ctx)
	if err != nil || p != domain.DefaultPreferences() {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	want := domain.Preferences{Theme: "dark", Period: "2026-12"}
	if err = s.SavePreferences(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Preferences(ctx)
	if err != nil || got != want {
		t.Fatalf("reopen: %+v %v", got, err)
	}
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != SchemaVersion {
		t.Fatalf("schema %d %v", version, err)
	}
}
func TestInvalidSettingsRetainPrevious(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	for _, p := range []domain.Preferences{{Theme: "invalid"}, {Theme: "light", Period: "2026-13"}, {Theme: "light", Period: "2026-1"}} {
		if err = s.SavePreferences(ctx, p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	got, err := s.Preferences(ctx)
	if err != nil || got != domain.DefaultPreferences() {
		t.Fatalf("changed: %+v %v", got, err)
	}
}
func TestRejectFutureSchema(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(dir); err == nil {
		_ = s.Close()
		t.Fatal("accepted future schema")
	}
}
func TestInvalidPath(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "file")
	if err := os.WriteFile(f, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(f); err == nil {
		_ = s.Close()
		t.Fatal("accepted file as directory")
	}
}
