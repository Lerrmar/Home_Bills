package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
)

func TestFinalAuditSyntheticIndependent(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	account := func(provider int64) int64 {
		id, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: provider, Number: "000001", Active: true})
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	a, b := account(1), account(2)
	ptr := func(x int64) *int64 { return &x }
	doc := func(name, period string, ac int64, payable, accrued *int64, confirmed, preferred bool) int64 {
		id, dup, e := s.ImportDocument(ctx, name+".pdf", demoPDF(name))
		if e != nil || dup {
			t.Fatal(e, dup)
		}
		if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &ac, Period: period, Amount: payable, Accrued: accrued, Confirmed: confirmed, Preferred: preferred}); e != nil {
			t.Fatal(e)
		}
		return id
	}
	x := doc("first", "2024-12", a, ptr(10001), ptr(10001), true, false)
	y := doc("other", "2024-12", b, ptr(502), ptr(502), true, false)
	_ = doc("credit", "2025-01", a, ptr(0), ptr(-100), true, false)
	_ = doc("unknown", "2025-01", b, ptr(0), nil, true, false)
	pay := func(id, amount int64, ref string, excess bool) (int64, error) {
		return s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: amount, PaidOn: "2025-02-01", Reference: ref, AllowExcess: excess})
	}
	for _, in := range []struct {
		id, amount int64
		ref        string
	}{{x, 6000, "a1"}, {x, 4001, "a2"}, {y, 201, "b1"}} {
		if _, e := pay(in.id, in.amount, in.ref, false); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := pay(x, 1, "extra", false); !errors.Is(e, domain.ErrPaymentExcess) {
		t.Fatal(e)
	}
	extra, e := pay(x, 1, "extra", true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := pay(x, 1, "extra", true); !errors.Is(e, domain.ErrPaymentReference) {
		t.Fatal(e)
	}
	read := func() analytics.Report {
		r, e := s.Analytics(ctx, analytics.Filter{From: "2024-12", To: "2025-01"})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	r := read()
	if r.Total.Accrued == nil || *r.Total.Accrued != 10403 || r.Total.Paid != 10203 || r.Total.CoveredPaid != 10202 || r.Total.Unknown != 1 || r.Months[0].Paid != 10203 || r.Months[1].Paid != 0 {
		t.Fatal(r.Total, r.Months)
	}
	t.Logf("step1: accrued=%d paid=%d covered=%d known=%d unknown=%d month-paid=%d/%d", *r.Total.Accrued, r.Total.Paid, r.Total.CoveredPaid, r.Total.Known, r.Total.Unknown, r.Months[0].Paid, r.Months[1].Paid)
	if e = s.VoidPayment(ctx, extra, "synthetic"); e != nil {
		t.Fatal(e)
	}
	_ = doc("revision", "2024-12", a, ptr(11001), ptr(11001), true, false)
	r = read()
	if *r.Total.Accrued != 402 || r.Total.Paid != 10202 || r.Total.CoveredPaid != 201 || r.Total.Unknown != 2 {
		t.Fatal(r.Total)
	}
	t.Logf("step2: conflicting revisions accrued=%d paid=%d covered=%d unknown=%d", *r.Total.Accrued, r.Total.Paid, r.Total.CoveredPaid, r.Total.Unknown)
	if e = s.SetDocumentActive(ctx, x, false); e != nil {
		t.Fatal(e)
	}
	r = read()
	if *r.Total.Accrued != 11403 || r.Total.Paid != 10202 || r.Total.CoveredPaid != 10202 || r.Total.Unknown != 1 {
		t.Fatal(r.Total)
	}
	t.Logf("step3: old PDF hidden accrued=%d paid=%d covered=%d unknown=%d", *r.Total.Accrued, r.Total.Paid, r.Total.CoveredPaid, r.Total.Unknown)
}

func TestFinalAuditInvalidBackupPeriod(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "synthetic.pdf", demoPDF("synthetic-original"))
	if e != nil {
		t.Fatal(e)
	}
	due := int64(10000)
	accrued := int64(7500)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &due, Accrued: &accrued, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-01"}); e != nil {
		t.Fatal(e)
	}
	f := analytics.Filter{From: "2025-01", To: "2025-12"}
	r, e := s.Analytics(ctx, f)
	if e != nil || r.Total.Accrued == nil || *r.Total.Accrued != 7500 || r.Total.Paid != 3000 {
		t.Fatal(r, e)
	}
	path := filepath.Join(t.TempDir(), "synthetic.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE documents SET period='2025-99'"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE payments SET period='2025-99',paid_on='2025-99-99'"); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.InspectBackup(ctx, path); e == nil {
		t.Fatal("preview accepted invalid dates")
	}
	if _, e = s.Restore(ctx, path); e == nil {
		t.Fatal("restore accepted invalid dates")
	}
	r, e = s.Analytics(ctx, f)
	if e != nil || r.Total.Accrued == nil || *r.Total.Accrued != 7500 || r.Total.Paid != 3000 {
		t.Fatal(r, e)
	}

}
func TestFinalAuditMalformedPrintedMoney(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for i, c := range []struct{ text, raw string }{
		{"АО ЕИРЦ ЛО\nСЧЁТ НА ОПЛАТУ ПО ЛС 000234 Ноябрь 2026\nНачислено за период: 123,456 руб.\nИтого к оплате за ЖКУ: 456,789 руб.", "ST00012|Name=ЕИРЦ ЛО|PersAcc=000234|PaymPeriod=112026|Sum=45678|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"},
		{"Resident ID\nЛ/с 00099\nНачислено за Ноябрь 2026 -0,001\nВсего к оплате -", "ST00012|Name=Resident ID|PersAcc=00099|PaymPeriod=112026|Sum=0|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"},
	} {
		r := recognition.Parse(c.text)
		q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: c.raw}})
		id, _, e := s.ImportDocument(ctx, "synthetic.pdf", demoPDF(c.text))
		if e != nil {
			t.Fatal(e)
		}
		if e = s.RecognizeAndRoute(ctx, id, r, q, "г. Примерск, ул. Тестовая, д. 42, кв. 105"); e != nil {
			t.Fatal(e)
		}
		docs, e := s.Documents(ctx)
		if e != nil {
			t.Fatal(e)
		}
		d := docs[0]
		if r.Amount != nil && r.Accrued != nil {
			t.Logf("case %d: parsed amount=%d accrued=%d QR warnings=%d confirmed=%v", i, *r.Amount, *r.Accrued, len(q.Warnings), d.Confirmed)
		}
		if r.Amount != nil || d.Confirmed {
			t.Errorf("case %d: malformed printed money was automatically confirmed, expected review", i)
		}
	}
}
