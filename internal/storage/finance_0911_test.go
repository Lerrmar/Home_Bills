package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/domain"
)

// Synthetic fixtures only. A cumulative payable on a subsequent PDF is not
// monthly accrual; no provider-reported credit or prior debt is a ledger event.
func TestFinance0911TenYearLedger(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	p, err := s.SaveProperty(ctx, domain.Property{Name: "Synthetic property", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	addAccount := func(provider int64, number string) int64 {
		t.Helper()
		id, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: provider, Number: number, Active: true})
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	a, oldService, newService := addAccount(1, "000991"), addAccount(2, "000991"), addAccount(3, "000991")
	makeDoc := func(note, period string, account, accrual, due int64, preferred bool) int64 {
		t.Helper()
		pdf := demoPDF(note)
		id, duplicate, e := s.ImportDocument(ctx, "synthetic.pdf", pdf)
		if e != nil || duplicate {
			t.Fatal("import", e)
		}
		again, duplicate, e := s.ImportWatchedDocument(ctx, "renamed.pdf", pdf)
		if e != nil || !duplicate || again != id {
			t.Fatal("duplicate did not resolve to original", e)
		}
		if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &account, Period: period, Amount: &due, Accrued: &accrual, Confirmed: true, Preferred: preferred}); e != nil {
			t.Fatal(e)
		}
		return id
	}
	first, second, negative := int64(0), int64(0), int64(0)
	var totalAccrued int64
	start := time.Date(2014, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 120; i++ {
		period := start.AddDate(0, i, 0).Format("2006-01")
		charge, due := int64(10000), int64(10000)
		if i == 1 { // next invoice carries previous debt in its payable
			charge, due = 9000, 19000
		} else if i == 2 { // signed adjustment: advance / nothing payable
			charge, due = -500, 0
		} else if i == 3 { // nonzero charge covered by an earlier advance
			charge, due = 750, 0
		}
		id := makeDoc(fmt.Sprintf("synthetic main %d", i), period, a, charge, due, false)
		switch i {
		case 0:
			first = id
		case 1:
			second = id
		case 2:
			negative = id
		}
		b := oldService
		if i >= 60 {
			b = newService
		}
		// Different service/provider with exactly the same synthetic account number.
		makeDoc(fmt.Sprintf("synthetic other %d", i), period, b, 3000, 3000, false)
		totalAccrued += charge + 3000
	}
	if _, err = s.SaveAccount(ctx, domain.Account{ID: oldService, PropertyID: p, ProviderID: 2, Number: "000991", Active: false}); err != nil {
		t.Fatal("archive old service", err)
	}
	paid, err := s.AddPayment(ctx, domain.PaymentInput{DocumentID: first, Amount: 4000, PaidOn: "2015-01-03", Reference: "synthetic-bank-operation"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddPayment(ctx, domain.PaymentInput{DocumentID: second, Amount: 4000, PaidOn: "2015-01-03", Reference: "synthetic-bank-operation"}); !errors.Is(err, domain.ErrPaymentReference) {
		t.Fatal("duplicate bank reference over year boundary", err)
	}
	if _, err = s.AddPayment(ctx, domain.PaymentInput{DocumentID: negative, Amount: 1, PaidOn: "2015-03-01"}); !errors.Is(err, domain.ErrPaymentExcess) {
		t.Fatal("zero payable accepted a new payment without explicit excess approval", err)
	}
	// A correction for December is imported before choosing the current version.
	revision := makeDoc("synthetic revised December", "2014-12", a, 11000, 11000, false)
	filter := analytics.Filter{From: "2014-12", To: "2024-11"}
	r, err := s.Analytics(ctx, filter)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total.Accrued == nil || *r.Total.Accrued != totalAccrued-10000 || r.Total.Paid != 4000 || r.Total.Unknown < 1 {
		t.Fatal("unselected revisions must not sum or erase payments", r.Total)
	}
	if _, err := s.AddPayment(ctx, domain.PaymentInput{DocumentID: revision, Amount: 1, PaidOn: "2015-01-04"}); !errors.Is(err, domain.ErrPaymentTarget) {
		t.Fatal("ambiguous version can be paid", err)
	}
	// Due notices for an ambiguous December must not be emitted.
	if err = s.SaveReminderRule(ctx, domain.ReminderRule{AccountID: a, PaymentDay: 15}, at("2015-01-01")); err != nil {
		t.Fatal(err)
	}
	state, err := s.RefreshNotifications(ctx, at("2015-03-20"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range state.Items {
		if n.Kind == "due" && n.ResolvedAt == "" && n.Period != "2015-01" {
			t.Fatal("unclear revision or zero-payable period produced due notice", n.Period)
		}
	}
	// Select only one current document; old bytes and existing payment remain.
	due, charge := int64(11000), int64(11000)
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: revision, PropertyID: &p, AccountID: &a, Period: "2014-12", Amount: &due, Accrued: &charge, Confirmed: true, Preferred: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.DocumentBytes(ctx, first); err != nil || !bytes.Equal(got, demoPDF("synthetic main 0")) {
		t.Fatal("original PDF lost", err)
	}
	r, err = s.Analytics(ctx, filter)
	if err != nil {
		t.Fatal(err)
	}
	totalAccrued += 1000
	if r.Total.Accrued == nil || *r.Total.Accrued != totalAccrued || r.Total.Paid != 4000 || r.Total.NegativeAccrued != -500 || r.Total.Known != 240 || len(r.Months) != 120 {
		t.Fatal("incorrect signed accrual / year aggregation", r.Total, len(r.Months))
	}
	var december, january, february analytics.Row
	for _, row := range r.Rows {
		if row.Account != a {
			continue
		}
		switch row.Period {
		case "2014-12":
			december = row
		case "2015-01":
			january = row
		case "2015-02":
			february = row
		}
	}
	if december.Payable == nil || *december.Payable != 11000 || december.PaidFor != 4000 ||
		january.Payable == nil || *january.Payable != 19000 || january.Accrued == nil || *january.Accrued != 9000 || january.PaidFor != 0 ||
		february.Payable == nil || *february.Payable != 0 || february.Accrued == nil || *february.Accrued != -500 || february.PaidFor != 0 {
		t.Fatal("monthly roles mixed", december, january, february)
	}
	state, err = s.RefreshNotifications(ctx, at("2015-03-20"))
	if err != nil {
		t.Fatal(err)
	}
	var dueDecember, dueJanuary bool
	for _, n := range state.Items {
		if n.Kind != "due" || n.ResolvedAt != "" {
			continue
		}
		switch n.Period {
		case "2014-12":
			dueDecember = strings.Contains(n.Detail, "70,00")
		case "2015-01":
			dueJanuary = strings.Contains(n.Detail, "190,00")
		default:
			t.Fatal("unexpected due period", n.Period)
		}
	}
	if !dueDecember || !dueJanuary {
		t.Fatal("period-scoped reminders must not carry or reallocate manual payments")
	}
	if _, err := s.AddPayment(ctx, domain.PaymentInput{DocumentID: revision, Amount: 7001, PaidOn: "2015-01-04"}); !errors.Is(err, domain.ErrPaymentExcess) {
		t.Fatal("old partial payment forgotten after revision", err)
	}
	if _, err := s.AddPayment(ctx, domain.PaymentInput{DocumentID: revision, Amount: 7000, PaidOn: "2015-01-04"}); err != nil {
		t.Fatal("cannot pay revised residual", err)
	}
	// Restarting persisted SQLite retains all PDF versions, including archived
	// service history, and retains allocations to the original document ID.
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 241 {
		t.Fatal("archive changed across restart", len(docs), err)
	}
	payments, err := s.Payments(ctx)
	if err != nil || len(payments) != 2 {
		t.Fatal("payment history changed", err)
	}
	found := false
	for _, pay := range payments {
		if pay.ID == paid && pay.DocumentID == first && pay.Period == "2014-12" {
			found = true
		}
	}
	if !found {
		t.Fatal("original payment allocation was changed")
	}
	r, err = s.Analytics(ctx, filter)
	if err != nil || r.Total.Accrued == nil || *r.Total.Accrued != totalAccrued || r.Total.Paid != 11000 {
		t.Fatal("statistics differ after restart", r.Total, err)
	}
}
