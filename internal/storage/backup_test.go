package storage

import (
	"bytes"
	"context"
	"database/sql"
	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRestorePreservesHistory(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "00001", Label: "Water", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	pdf := demoPDF("synthetic original")
	id, _, e := s.ImportWatchedDocument(ctx, "demo.pdf", pdf)
	if e != nil {
		t.Fatal(e)
	}
	amount, accrued := int64(10000), int64(7500)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &amount, Accrued: &accrued, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	pay, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-02"})
	if e != nil {
		t.Fatal(e)
	}
	receipt := demoPDF("receipt")
	if e = s.AttachReceipt(ctx, pay, "receipt.pdf", receipt); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveWatchSettings(ctx, domain.WatchSettings{Folder: t.TempDir(), Enabled: true, IntervalSeconds: 300}); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveReminderRule(ctx, domain.ReminderRule{AccountID: a, ExpectedDay: 12, PaymentDay: 20, LeadDays: 3}, at("2025-02-01")); e != nil {
		t.Fatal(e)
	}
	if e = s.ReadNotification(ctx, "", at("2025-02-01")); e != nil {
		t.Fatal(e)
	}
	r, e := s.Analytics(ctx, analytics.Filter{From: "2025-01", To: "2025-02"})
	if e != nil || *r.Total.Accrued != 7500 || r.Total.Paid != 3000 || r.Months[0].Paid != 3000 || r.Months[1].Paid != 0 {
		t.Fatal(r, e)
	}
	path := filepath.Join(t.TempDir(), "copy.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Backup(ctx, path); e == nil {
		t.Fatal("overwrite")
	}
	if current, e := os.ReadFile(path); e != nil || !bytes.Equal(current, original) {
		t.Fatal("overwritten", e)
	}
	if e = s.Reset(ctx); e != nil {
		t.Fatal(e)
	}
	safety, e := s.Restore(ctx, path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(safety); e != nil {
		t.Fatal(e)
	}
	if got, e := s.DocumentBytes(ctx, id); e != nil || !bytes.Equal(got, pdf) {
		t.Fatal("PDF", e)
	}
	if _, _, got, e := s.ReceiptBytes(ctx, pay); e != nil || !bytes.Equal(got, receipt) {
		t.Fatal("receipt", e)
	}
	if got, e := s.Payments(ctx); e != nil || len(got) != 1 || got[0].Amount != 3000 {
		t.Fatal(got, e)
	}
	if w, e := s.WatchSettings(ctx); e != nil || w.Enabled || w.IntervalSeconds != 300 {
		t.Fatal(w, e)
	}
	if _, dup, e := s.ImportWatchedDocument(ctx, "copy.pdf", pdf); e != nil || !dup {
		t.Fatal(dup, e)
	}
	n, e := s.RefreshNotifications(ctx, at("2025-02-01"))
	if e != nil || len(n.Rules) != 1 {
		t.Fatal(n, e)
	}
	for _, notice := range n.Items {
		if notice.Kind == "new" && notice.ReadAt == "" {
			t.Fatal("read state lost")
		}
	}
	// The safety copy can itself be restored, and must contain the pre-restore state.
	if _, e = s.Restore(ctx, safety); e != nil {
		t.Fatal(e)
	}
	if docs, e := s.Documents(ctx); e != nil || len(docs) != 0 {
		t.Fatal(docs, e)
	}
	// Damage a separate copy; current data must remain unchanged.
	bad := filepath.Join(t.TempDir(), "bad.homebills")
	if e = os.WriteFile(bad, original, 0600); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", bad)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE document_blobs SET content=zeroblob(length(content))"); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = s.Restore(ctx, bad); e == nil {
		t.Fatal("bad hash accepted")
	}
	if docs, e := s.Documents(ctx); e != nil || len(docs) != 0 {
		t.Fatal(docs, e)
	}
	db, e = sql.Open("sqlite", bad)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("PRAGMA user_version=999"); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = s.Restore(ctx, bad); e == nil {
		t.Fatal("future schema accepted")
	}
}

func TestRestoreRejectsInvalidQRWithoutReplacingCurrentDatabase(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	pdf := demoPDF("qr validation")
	id, _, e := s.ImportDocument(ctx, "test.pdf", pdf)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"status":"found","codes":null,"warnings":[]}`, `{"status":"invented","codes":[],"warnings":[]}`, `{"status":"found","codes":[{"format":"ST00012","page":99}],"warnings":[]}`} {
		db, e := sql.Open("sqlite", path)
		if e != nil {
			t.Fatal(e)
		}
		_, e = db.Exec("UPDATE documents SET qr_json=?", raw)
		db.Close()
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Restore(ctx, path); e == nil {
			t.Fatal("invalid QR accepted", raw)
		}
		got, e := s.DocumentBytes(ctx, id)
		if e != nil || !bytes.Equal(got, pdf) {
			t.Fatal("original lost", e)
		}
	}
	// Already-present corrupt QR remains readable and must not yield payment data.
	if _, e = s.db.Exec("UPDATE documents SET qr_json=?", `{"status":"found","codes":null}`); e != nil {
		t.Fatal(e)
	}
	docs, e := s.Documents(ctx)
	if e != nil || len(docs) != 1 || docs[0].QR.Status != "error" || docs[0].QR.Codes == nil || len(docs[0].QR.Warnings) == 0 {
		t.Fatal(docs, e)
	}
}
