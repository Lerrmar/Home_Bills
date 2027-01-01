package storage

import (
	"bytes"
	"context"
	"database/sql"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"path/filepath"
	"testing"
)

func TestWatchPersistentDedupAndDelete(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	data := demoPDF("synthetic folder import")
	setting := domain.WatchSettings{Folder: t.TempDir(), Enabled: true, IntervalSeconds: 300}
	if e = s.SaveWatchSettings(ctx, setting); e != nil {
		t.Fatal(e)
	}
	id, dup, e := s.ImportWatchedDocument(ctx, "a.pdf", data)
	if e != nil || dup {
		t.Fatal(id, dup, e)
	}
	if ids, e := s.PendingWatched(ctx); e != nil || len(ids) != 1 || ids[0] != id {
		t.Fatal(ids, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if p, e := s.WatchSettings(ctx); e != nil || p != setting {
		t.Fatal(p, e)
	}
	if got, dup, e := s.ImportWatchedDocument(ctx, "renamed.pdf", data); e != nil || !dup || got != id {
		t.Fatal(got, dup, e)
	}
	if ids, e := s.PendingWatched(ctx); e != nil || len(ids) != 1 {
		t.Fatal(ids, e)
	}
	if e = s.RecognizeAndRoute(ctx, id, domain.Recognition{Status: "unknown"}, domain.QRAnalysis{Status: "error"}, ""); e != nil {
		t.Fatal(e)
	}
	if ids, e := s.PendingWatched(ctx); e != nil || len(ids) != 0 {
		t.Fatal(ids, e)
	}
	if e = s.SetDocumentActive(ctx, id, false); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteArchived(ctx, "document", id); e != nil {
		t.Fatal(e)
	}
	if got, dup, e := s.ImportWatchedDocument(ctx, "a.pdf", data); e != nil || !dup || got != 0 {
		t.Fatal(got, dup, e)
	}
	if _, dup, e := s.ImportDocument(ctx, "manual.pdf", data); e != nil || dup {
		t.Fatal(dup, e)
	}
	if e = s.Reset(ctx); e != nil {
		t.Fatal(e)
	}
	if p, e := s.WatchSettings(ctx); e != nil || p.Enabled || p.Folder != "" {
		t.Fatal(p, e)
	}
	if _, dup, e := s.ImportWatchedDocument(ctx, "a.pdf", data); e != nil || dup {
		t.Fatal(dup, e)
	}
}

func TestUpgradeV7WithOriginalAndPayment(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range migrationFiles[:7] {
		b, e := migrations.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("PRAGMA user_version=7"); e != nil {
		t.Fatal(e)
	}
	old := &Store{db: db}
	original := demoPDF("synthetic original")
	id, _, e := old.ImportDocument(ctx, "original.pdf", original)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'0001'); UPDATE documents SET account_id=1,period='2025-01',amount=10000,confirmed=1,confirmation_source='manual' WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	payID, e := old.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 5000, PaidOn: "2025-02-01"})
	if e != nil {
		t.Fatal(e)
	}
	if e = old.AttachReceipt(ctx, payID, "receipt.pdf", demoPDF("receipt")); e != nil {
		t.Fatal(e)
	}
	if e = old.Close(); e != nil {
		t.Fatal(e)
	}
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if p, e := s.WatchSettings(ctx); e != nil || p.Enabled || p.Folder != "" {
		t.Fatal(p, e)
	}
	if b, e := s.DocumentBytes(ctx, id); e != nil || !bytes.Equal(b, original) {
		t.Fatal("original lost", e)
	}
	if payments, e := s.Payments(ctx); e != nil || len(payments) != 1 || payments[0].Amount != 5000 {
		t.Fatal(payments, e)
	}
	if _, _, _, e = s.ReceiptBytes(ctx, payID); e != nil {
		t.Fatal(e)
	}
	if got, dup, e := s.ImportWatchedDocument(ctx, "copy.pdf", original); e != nil || !dup || got != id {
		t.Fatal(got, dup, e)
	}
	if pending, e := s.PendingWatched(ctx); e != nil || len(pending) != 0 {
		t.Fatal(pending, e)
	}
}

func TestWatchedNamesOnlyProcessedAndConfirmed(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id, _, e := s.ImportWatchedDocument(ctx, "download.pdf", demoPDF("name test"))
	if e != nil {
		t.Fatal(e)
	}
	docs, e := s.Documents(ctx)
	if e != nil || len(docs) != 1 {
		t.Fatal(e)
	}
	hash := docs[0].SHA256
	check := func(want string) {
		t.Helper()
		names, e := s.WatchedNames(ctx)
		if e != nil || names[hash] != want {
			t.Fatal(names, e, want)
		}
	}
	check("")
	if e = s.RecognizeAndRoute(ctx, id, domain.Recognition{Status: "unknown"}, domain.QRAnalysis{Status: "error"}, ""); e != nil {
		t.Fatal(e)
	}
	check("На проверку — " + hash[:12])
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Квартира тест", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "TEST", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(100)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-11", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	check("Ноябрь 2026 — Квартира тест — Resident ID")
	if e = s.SetDocumentActive(ctx, id, false); e != nil {
		t.Fatal(e)
	}
	check("")
	if e = s.DeleteArchived(ctx, "document", id); e != nil {
		t.Fatal(e)
	}
	check("")
}
