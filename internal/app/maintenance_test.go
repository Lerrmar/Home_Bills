package app

import (
	"context"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func TestResetRequiresConfirmation(t *testing.T) {
	db, e := storage.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.SaveProperty(context.Background(), domain.Property{Name: "Demo", Active: true}); e != nil {
		t.Fatal(e)
	}
	svc := New(db)
	if e = svc.ResetDatabase("delete"); e == nil {
		t.Fatal("unconfirmed reset")
	}
	c, e := svc.GetCatalog()
	if e != nil || len(c.Properties) != 1 {
		t.Fatal("data lost", e)
	}
	if e = svc.ResetDatabase("УДАЛИТЬ"); e != nil {
		t.Fatal(e)
	}
	c, e = svc.GetCatalog()
	if e != nil || len(c.Properties) != 0 || len(c.Providers) != 4 {
		t.Fatal("reset failed", e)
	}
}
