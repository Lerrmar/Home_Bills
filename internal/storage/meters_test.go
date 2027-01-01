package storage

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"path/filepath"
	"testing"
)

func TestMeterMigrationAndOldBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range migrationFiles[:9] {
		b, e := migrations.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("PRAGMA user_version=9"); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	old := filepath.Join(t.TempDir(), "old.homebills")
	data, e := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = data.Exec("VACUUM INTO ?", old); e != nil {
		t.Fatal(e)
	}
	data.Close()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id, _, e := s.ImportDocument(ctx, "synthetic.pdf", demoPDF("meter-test"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SaveMeters(ctx, id, []recognition.MeterReading{{Resource: "ГВС", Meter: "00001", Previous: "0"}}); e != nil {
		t.Fatal(e)
	}
	r, e := s.MeterDocuments(ctx)
	if e != nil || len(r) != 1 || !r[0].Scanned || r[0].Selected || r[0].Readings[0].Previous != "0" {
		t.Fatal(r, e)
	}
	backup := filepath.Join(t.TempDir(), "new.homebills")
	if e = s.Backup(ctx, backup); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Restore(ctx, old); e != nil {
		t.Fatal(e)
	}
	r, e = s.MeterDocuments(ctx)
	if e != nil || len(r) != 0 {
		t.Fatal(r, e)
	}
	if _, e = s.Restore(ctx, backup); e != nil {
		t.Fatal(e)
	}
	r, e = s.MeterDocuments(ctx)
	if e != nil || len(r) != 1 || r[0].Readings[0].Previous != "0" {
		t.Fatal(r, e)
	}
	if e = s.Reset(ctx); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM meter_documents").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}

func TestPaymentCandidateExcludesDuplicateAndPaid(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	sum := int64(10000)
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("candidate"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &sum, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	d, number, code, e := s.PaymentCandidate(ctx, id)
	if e != nil || d.ID != id || number != "000001" || code != "residentid" {
		t.Fatal(d.ID, number, code, e)
	}
	other, _, e := s.ImportDocument(ctx, "demo2.pdf", demoPDF("candidate2"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: other, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &sum, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	d, _, _, e = s.PaymentCandidate(ctx, id)
	if e != nil || d.ID != 0 {
		t.Fatal(d.ID, e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &sum, Confirmed: true, Preferred: true}); e != nil {
		t.Fatal(e)
	}
	d, _, _, e = s.PaymentCandidate(ctx, id)
	if e != nil || d.ID != id {
		t.Fatal(d.ID, e)
	}
	if _, e = s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 100, PaidOn: "2026-02-01"}); e != nil {
		t.Fatal(e)
	}
	d, _, _, e = s.PaymentCandidate(ctx, id)
	if e != nil || d.ID != 0 {
		t.Fatal(d.ID, e)
	}
}

func BenchmarkPaymentCandidate(b *testing.B) {
	ctx := context.Background()
	s, e := Open(b.TempDir())
	if e != nil {
		b.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if e != nil {
		b.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Active: true})
	if e != nil {
		b.Fatal(e)
	}
	// Metadata-only synthetic rows; selected version is unambiguous. No originals needed for this query.
	for i := 1; i <= 1000; i++ {
		preferred := 0
		if i == 1000 {
			preferred = 1
		}
		if _, e = s.db.Exec("INSERT INTO documents(sha256,original_name,size,imported_at,source,account_id,period,amount,confirmed,preferred) VALUES(?,?,?,?,?,?,?,?,?,?)", fmt.Sprintf("%064d", i), "synthetic.pdf", 100, "2026-01-01", "manual", a, "2026-01", 1000, 1, preferred); e != nil {
			b.Fatal(e)
		}
	}
	b.Run("single", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			d, _, _, e := s.PaymentCandidate(ctx, 1000)
			if e != nil || d.ID != 1000 {
				b.Fatal(e)
			}
		}
	})
	b.Run("archive", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			d, e := s.Documents(ctx)
			if e != nil || len(d) != 1000 {
				b.Fatal(e)
			}
		}
	})
}

func TestMeterDocumentPropertyIdentity(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.SaveProperty(ctx, domain.Property{Name: "Synthetic property", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "TEST001", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := s.ImportDocument(ctx, "synthetic.pdf", demoPDF("meter-property"))
	if err != nil {
		t.Fatal(err)
	}
	amount := int64(100)
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &amount, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveMeters(ctx, id, []recognition.MeterReading{{Resource: "ХВС", Meter: "TEST", Unit: "м³", Usage: "0"}}); err != nil {
		t.Fatal(err)
	}
	docs, err := s.MeterDocuments(ctx)
	if err != nil || len(docs) != 1 || docs[0].PropertyID == nil || *docs[0].PropertyID != p || docs[0].AccountID == nil || *docs[0].AccountID != a || !docs[0].Selected || docs[0].Readings[0].Usage != "0" {
		t.Fatal(docs, err)
	}
}
