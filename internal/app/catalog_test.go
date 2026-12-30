package app

import (
	"errors"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func TestCatalogService(t *testing.T) {
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db)
	c, err := s.GetCatalog()
	if err != nil || len(c.Providers) != 4 {
		t.Fatalf("catalog %+v %v", c, err)
	}
	id, err := s.SaveProperty(domain.Property{Name: "Учебный объект", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	a := domain.Account{PropertyID: id, ProviderID: c.Providers[0].ID, Number: "00-TEST", Active: true}
	if _, err = s.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveAccount(a); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("unsafe or missing error %v", err)
	}
	if _, err = New(nil).GetCatalog(); err == nil {
		t.Fatal("missing database accepted")
	}
	if _, err = New(nil).SaveProperty(domain.Property{Name: "Test"}); err == nil {
		t.Fatal("missing database accepted")
	}
}
