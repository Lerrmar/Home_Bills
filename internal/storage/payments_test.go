package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func TestPaymentLedger(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProperty(ctx, domain.Property{Name: "Demo", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 2, Number: "000001", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	amount := int64(10000)
	makeDoc := func(name, period string, account int64, preferred bool) int64 {
		id, _, e := s.ImportDocument(ctx, name+".pdf", demoPDF(name))
		if e != nil {
			t.Fatal(e)
		}
		if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &account, Period: period, Amount: &amount, Confirmed: true, Preferred: preferred}); e != nil {
			t.Fatal(e)
		}
		return id
	}
	doc := makeDoc("invoice", "2025-01", a, false)
	other := makeDoc("other", "2025-01", b, false)
	later := makeDoc("later", "2025-02", a, false)
	in := domain.PaymentInput{DocumentID: doc, Amount: 4000, PaidOn: "2025-02-01", Reference: "demo-ref"}
	first, err := s.AddPayment(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddPayment(ctx, in); !errors.Is(err, domain.ErrPaymentReference) {
		t.Fatal("duplicate reference", err)
	}
	in.DocumentID = later
	if _, err = s.AddPayment(ctx, in); !errors.Is(err, domain.ErrPaymentReference) {
		t.Fatal("reference repeated across months", err)
	}
	in.DocumentID = doc
	in.Reference = ""
	if _, err = s.AddPayment(ctx, in); !errors.Is(err, domain.ErrPaymentDuplicate) {
		t.Fatal("possible duplicate missed", err)
	}
	in.Amount = 6000
	in.Reference = "demo-ref-2"
	second, err := s.AddPayment(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Amount = 1
	in.Reference = "demo-extra"
	if _, err = s.AddPayment(ctx, in); !errors.Is(err, domain.ErrPaymentExcess) {
		t.Fatal("overpayment without consent", err)
	}
	in.AllowExcess = true
	extra, err := s.AddPayment(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	in.AllowExcess = false
	in.DocumentID = other
	in.Amount = 1000
	in.Reference = "demo-ref"
	otherPay, err := s.AddPayment(ctx, in)
	if err != nil {
		t.Fatal("other LS isolated", err)
	}
	// Original receipt is immutable, duplicate across active records rejected.
	receipt := demoPDF("synthetic receipt")
	if err = s.AttachReceipt(ctx, first, "receipt.pdf", receipt); err != nil {
		t.Fatal(err)
	}
	if err = s.AttachReceipt(ctx, second, "copy.pdf", receipt); !errors.Is(err, domain.ErrReceiptExists) {
		t.Fatal("duplicate receipt", err)
	}
	name, mime, got, err := s.ReceiptBytes(ctx, first)
	if err != nil || name != "receipt.pdf" || mime != "application/pdf" || !bytes.Equal(got, receipt) {
		t.Fatal("receipt mismatch", err)
	}
	if err = s.VoidPayment(ctx, first, "incorrect record"); err != nil {
		t.Fatal(err)
	}
	if err = s.VoidPayment(ctx, first, "again"); !errors.Is(err, domain.ErrPaymentVoided) {
		t.Fatal(err)
	}
	if err = s.AttachReceipt(ctx, second, "corrected.pdf", receipt); err != nil {
		t.Fatal("reuse attachment from void record", err)
	}
	// Versions of one month share the same allocations, not the next month.
	revision := makeDoc("revision", "2025-01", a, true)
	in.DocumentID = doc
	in.Reference = "old"
	if _, err = s.AddPayment(ctx, in); !errors.Is(err, domain.ErrPaymentTarget) {
		t.Fatal("non-current version used", err)
	}
	in.DocumentID = revision
	in.Amount = 3999
	in.Reference = "remaining"
	if _, err = s.AddPayment(ctx, in); err != nil {
		t.Fatal("revised version shares payments", err)
	}
	in.DocumentID = later
	in.Amount = 10000
	in.Reference = "later"
	if _, err = s.AddPayment(ctx, in); err != nil {
		t.Fatal("different period", err)
	}
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: doc, PropertyID: &p, AccountID: &a, Period: "2025-03", Amount: &amount, Confirmed: true}); !errors.Is(err, domain.ErrDocumentHasPayments) {
		t.Fatal("changed payment source period", err)
	}
	if _, err = s.SaveAccount(ctx, domain.Account{ID: a, PropertyID: p, ProviderID: 1, Number: "000002", Active: true}); !errors.Is(err, domain.ErrAccountHasPayments) {
		t.Fatal("payment account identity changed", err)
	}
	if err = s.SetDocumentActive(ctx, doc, false); err != nil {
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
	rows, err := s.Payments(ctx)
	if err != nil || len(rows) != 6 {
		t.Fatalf("history count %d %v", len(rows), err)
	}
	var sum int64
	for _, r := range rows {
		if r.AccountID == a && r.Period == "2025-01" && r.VoidedAt == "" {
			sum += r.Amount
		}
		if r.ID == extra || r.ID == otherPay {
			if r.VoidedAt != "" {
				t.Fatal("unrelated void")
			}
		}
	}
	if sum != 10000 {
		t.Fatal("wrong sum", sum)
	}
	if _, _, got, err = s.ReceiptBytes(ctx, first); err != nil || !bytes.Equal(got, receipt) {
		t.Fatal("voided receipt lost", err)
	}
}
func TestUpgradeV5PaymentTables(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range migrationFiles[:5] {
		b, e := migrations.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, err = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); PRAGMA user_version=5"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.Payments(ctx)
	if err != nil || len(rows) != 0 {
		t.Fatal(err)
	}
	cat, err := s.Catalog(ctx)
	if err != nil || len(cat.Properties) != 1 {
		t.Fatal("migration lost data", err)
	}
}
