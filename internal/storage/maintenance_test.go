package storage

import (
	"context"
	"errors"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func TestDeleteArchivedAndReset(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Demo", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	d, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("demo"))
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(10000)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: d, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "document", d); !errors.Is(e, ErrArchivedOnly) {
		t.Fatal("active PDF", e)
	}
	if e = s.SetDocumentActive(ctx, d, false); e != nil {
		t.Fatal(e)
	}
	if e = s.SavePreferences(ctx, domain.Preferences{Theme: "dark", Period: "2025-01"}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveAccount(ctx, domain.Account{ID: a, PropertyID: p, ProviderID: 1, Number: "000001", Active: false}); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "account", a); !errors.Is(e, ErrHasDependencies) {
		t.Fatal("linked account", e)
	}
	if e = s.DeleteArchived(ctx, "document", d); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DocumentBytes(ctx, d); e == nil {
		t.Fatal("blob remains")
	}
	if e = s.DeleteArchived(ctx, "account", a); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveProperty(ctx, domain.Property{ID: p, Name: "Demo", Active: false}); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "property", p); e != nil {
		t.Fatal(e)
	}
	if _, dup, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("demo")); e != nil || dup {
		t.Fatal("reimport", e)
	}
	// Build a fresh linked paid document with a receipt; individual deletion must preserve history.
	p, e = s.SaveProperty(ctx, domain.Property{Name: "Demo 2", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e = s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000002", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	d, _, e = s.ImportDocument(ctx, "paid.pdf", demoPDF("paid"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: d, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	pay, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: d, Amount: 100, PaidOn: "2025-01-01"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.AttachReceipt(ctx, pay, "receipt.pdf", demoPDF("receipt")); e != nil {
		t.Fatal(e)
	}
	if e = s.VoidPayment(ctx, pay, "test"); e != nil {
		t.Fatal(e)
	}
	if e = s.SetDocumentActive(ctx, d, false); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "document", d); !errors.Is(e, ErrHasDependencies) {
		t.Fatal("voided history", e)
	}
	// Inject an error near the end of reset and verify all earlier deletions roll back.
	if _, e = s.db.Exec("CREATE TRIGGER stop_reset BEFORE DELETE ON providers BEGIN SELECT RAISE(ABORT,'test'); END"); e != nil {
		t.Fatal(e)
	}
	if e = s.Reset(ctx); e == nil {
		t.Fatal("unexpected success")
	}
	if _, _, _, e = s.ReceiptBytes(ctx, pay); e != nil {
		t.Fatal("lost receipt on rollback", e)
	}
	if _, e = s.db.Exec("DROP TRIGGER stop_reset"); e != nil {
		t.Fatal(e)
	}
	if e = s.Reset(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	cat, e := s.Catalog(ctx)
	if e != nil || len(cat.Properties) != 0 || len(cat.Accounts) != 0 || len(cat.Providers) != 4 {
		t.Fatal("reset catalog", e)
	}
	docs, e := s.Documents(ctx)
	if e != nil || len(docs) != 0 {
		t.Fatal("reset docs", e)
	}
	payments, e := s.Payments(ctx)
	if e != nil || len(payments) != 0 {
		t.Fatal("reset payments", e)
	}
	prefs, e := s.Preferences(ctx)
	if e != nil || prefs != domain.DefaultPreferences() {
		t.Fatal("reset prefs", e)
	}
	var n int
	for _, table := range []string{"document_blobs", "payment_receipts", "property_aliases"} {
		if e = s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); e != nil || n != 0 {
			t.Fatal("not empty", table, e)
		}
	}
	if _, dup, e := s.ImportDocument(ctx, "paid.pdf", demoPDF("paid")); e != nil || dup {
		t.Fatal("reimport after reset", e)
	}
}

func TestDeleteArchivedProviderAndMergedSource(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProvider(ctx, domain.Provider{Name: "Test provider", Active: false})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "provider", p); e != nil {
		t.Fatal(e)
	}
	c, e := s.Catalog(ctx)
	if e != nil {
		t.Fatal(e)
	}
	v := c.Providers[0]
	v.Active = false
	if _, e = s.SaveProvider(ctx, v); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "provider", v.ID); !errors.Is(e, ErrBuiltinProvider) {
		t.Fatal(e)
	}
	a, e := s.SaveProperty(ctx, domain.Property{Name: "Original", Address: "г. Примерск, ул. Тестовая, д. 1, кв. 1", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.SaveProperty(ctx, domain.Property{Name: "Alternative", Address: "г. Примерск, ул. Новая, д. 1, кв. 1", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.MergeProperties(ctx, b, a); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "property", b); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM property_aliases WHERE property_id=?", a).Scan(&n); e != nil || n != 2 {
		t.Fatal("aliases lost", e)
	}
}
