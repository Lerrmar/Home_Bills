package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func TestUpgradeV1PreservesPreferences(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/001_preferences.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(body) + "; UPDATE preferences SET theme='dark',period='2026-11'; PRAGMA user_version=1;"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := s.Preferences(ctx)
	if err != nil || p.Theme != "dark" || p.Period != "2026-11" {
		t.Fatalf("preferences: %+v %v", p, err)
	}
	c, err := s.Catalog(ctx)
	if err != nil || len(c.Providers) != 4 || len(c.Properties) != 0 || len(c.Accounts) != 0 {
		t.Fatalf("catalog: %+v %v", c, err)
	}
	var v int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != SchemaVersion {
		t.Fatalf("version %d %v", v, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err = s.Catalog(ctx)
	if err != nil || len(c.Providers) != 4 {
		t.Fatalf("seed repeated: %+v %v", c, err)
	}
}

func TestMigrationRollsBackOnConflict(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b, _ := migrations.ReadFile("migrations/001_preferences.sql")
	if _, err = db.Exec(string(b) + "; PRAGMA user_version=1; CREATE TABLE providers(id INTEGER PRIMARY KEY);"); err != nil {
		t.Fatal(err)
	}
	if err = migrate(context.Background(), db); err == nil {
		t.Fatal("expected failure")
	}
	var v, n int
	if err = db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != 1 {
		t.Fatalf("version %d %v", v, err)
	}
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='properties'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("partial migration %d %v", n, err)
	}
}

func TestSixSyntheticAccounts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	area := 45.25
	p1, err := s.SaveProperty(ctx, domain.Property{Name: "Тестовый объект А", Area: &area, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.SaveProperty(ctx, domain.Property{Name: "Тестовый объект Б", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, p := range c.Providers {
		ids[p.Code] = p.ID
	}
	// Synthetic account identifiers: model the observed distribution, not actual receipts.
	inputs := []domain.Account{
		{PropertyID: p1, ProviderID: ids["residentid"], Number: "000001", Namespace: "Учебная УК", Active: true},
		{PropertyID: p2, ProviderID: ids["residentid"], Number: "000002", Namespace: "Учебная УК", Active: true},
		{PropertyID: p1, ProviderID: ids["rtk"], Number: "000001", Active: true},
		{PropertyID: p2, ProviderID: ids["rtk"], Number: "RTK-TEST-02", Active: true},
		{PropertyID: p1, ProviderID: ids["epd47"], Number: "000000000003", Active: true},
		{PropertyID: p2, ProviderID: ids["rks"], Number: "0000000004", Active: true},
	}
	for i := range inputs {
		inputs[i].ID, err = s.SaveAccount(ctx, inputs[i])
		if err != nil {
			t.Fatal(err)
		}
	}
	duplicate := inputs[0]
	duplicate.ID = 0
	duplicate.PropertyID = p2
	duplicate.Namespace = " учебная ук "
	if _, err = s.SaveAccount(ctx, duplicate); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("duplicate %v", err)
	}
	duplicate.Namespace = "Другой раздел"
	if _, err = s.SaveAccount(ctx, duplicate); err != nil {
		t.Fatal(err)
	}
	bad := inputs[0]
	bad.ID = 0
	bad.PropertyID = 99999
	if _, err = s.SaveAccount(ctx, bad); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bad foreign key %v", err)
	}
	if _, err = s.db.Exec("INSERT INTO accounts(property_id,provider_id,external_account_number) VALUES(99999,?, 'TEST')", ids["rtk"]); err == nil {
		t.Fatal("foreign key ignored")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err = s.Catalog(ctx)
	if err != nil || len(c.Accounts) != 7 || len(c.Properties) != 2 {
		t.Fatalf("reopened %+v %v", c, err)
	}
	for _, want := range inputs {
		found := false
		for _, got := range c.Accounts {
			if got.ID == want.ID {
				found = true
				if got != want {
					t.Fatalf("account mismatch %+v %+v", want, got)
				}
			}
		}
		if !found {
			t.Fatal("missing account")
		}
	}
	for _, p := range c.Properties {
		if p.ID == p1 && (p.Area == nil || *p.Area != area) {
			t.Fatal("area lost")
		}
		if p.ID == p2 && p.Area != nil {
			t.Fatal("unknown area converted to number")
		}
	}
}

func TestArchiveRestoreAndEdit(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := domain.Property{Name: "Учебный объект", Active: true}
	p.ID, err = s.SaveProperty(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	v := domain.Provider{Name: "Учебный поставщик", Active: true}
	v.ID, err = s.SaveProvider(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	a := domain.Account{PropertyID: p.ID, ProviderID: v.ID, Number: "000X", Active: true}
	a.ID, err = s.SaveAccount(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	p.Active = false
	if _, err = s.SaveProperty(ctx, p); err != nil {
		t.Fatal(err)
	}
	b := a
	b.ID = 0
	b.Number = "000Y"
	if _, err = s.SaveAccount(ctx, b); !errors.Is(err, domain.ErrInactiveParent) {
		t.Fatalf("new hidden account %v", err)
	}
	c, err := s.Catalog(ctx)
	if err != nil || len(c.Accounts) != 1 || !c.Accounts[0].Active {
		t.Fatalf("archive destroyed flag %+v %v", c, err)
	}
	a.Active = false
	if _, err = s.SaveAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	a.Active = true
	if _, err = s.SaveAccount(ctx, a); !errors.Is(err, domain.ErrInactiveParent) {
		t.Fatalf("restore under archive %v", err)
	}
	p.Active = true
	p.Name = "Изменённый объект"
	if _, err = s.SaveProperty(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	v.Active = false
	if _, err = s.SaveProvider(ctx, v); err != nil {
		t.Fatal(err)
	}
	v.Active = true
	v.Website = "https://example.test/"
	if _, err = s.SaveProvider(ctx, v); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveProvider(ctx, domain.Provider{Name: "  УЧЕБНЫЙ ПОСТАВЩИК ", Active: true}); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("duplicate provider %v", err)
	}
	c, err = s.Catalog(ctx)
	if err != nil || !c.Accounts[0].Active || c.Properties[0].Name != p.Name {
		t.Fatalf("restore %+v %v", c, err)
	}
}

func TestProviderCodeCannotBeEdited(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	c, err := s.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p := c.Providers[0]
	code := p.Code
	p.Code = "changed"
	p.Name = "Учебное имя"
	if _, err = s.SaveProvider(ctx, p); err != nil {
		t.Fatal(err)
	}
	c, err = s.Catalog(ctx)
	if err != nil || c.Providers[0].Code != code || c.Providers[0].Name != p.Name {
		t.Fatalf("code changed %+v %v", c, err)
	}
}
