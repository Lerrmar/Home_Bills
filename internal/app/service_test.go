package app

import (
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"testing"
)

func TestServiceLifecycle(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(db)
	state, err := svc.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if state.Version != domain.Version || state.SchemaVersion != storage.SchemaVersion || state.CurrentPeriod == "" {
		t.Fatalf("state %+v", state)
	}
	p := domain.Preferences{Theme: "dark", Period: "2025-03"}
	if got, err := svc.SavePreferences(p); err != nil || got != p {
		t.Fatalf("save %+v %v", got, err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	state, err = New(db).Bootstrap()
	if err != nil || state.Preferences != p {
		t.Fatalf("restart %+v %v", state, err)
	}
}
func TestUnavailableStorage(t *testing.T) {
	svc := New(nil)
	if _, err := svc.Bootstrap(); err == nil {
		t.Fatal("bootstrap succeeded")
	}
	if _, err := svc.SavePreferences(domain.DefaultPreferences()); err == nil {
		t.Fatal("save succeeded")
	}
}
