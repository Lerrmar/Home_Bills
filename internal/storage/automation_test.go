package storage

import (
	"context"
	"database/sql"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"path/filepath"
	"testing"
)

func TestAutomaticRoutingMergeAndHistory(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	amount := int64(10000)
	route := func(note, ls, address string, conflict bool) domain.Document {
		id, _, e := s.ImportDocument(ctx, note+".pdf", demoPDF(note))
		if e != nil {
			t.Fatal(e)
		}
		r := domain.Recognition{Status: "recognized", Provider: "residentid", Account: ls, Period: "2025-01", Amount: &amount}
		raw := "ST00012|Name=Resident ID|PersAcc=" + ls + "|PaymPeriod=012025|Sum=10000|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"
		if conflict {
			raw += "|Sum=99"
		}
		q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: raw}})
		if e = s.RecognizeAndRoute(ctx, id, r, q, address); e != nil {
			t.Fatal(e)
		}
		docs, e := s.Documents(ctx)
		if e != nil {
			t.Fatal(e)
		}
		return docs[0]
	}
	a := route("a", "00001", "г. Примерск, ул. Тестовая, д. 42, кв. 105", false)
	b := route("b", "00002", "Примерск г, Тестовая ул, 42, 105", false)
	c := route("c", "00003", "г. Примерск, ул. Новая, д. 42, кв. 105", false)
	if !a.Confirmed || a.ConfirmationSource != "automatic" || b.PropertyID == nil || a.PropertyID == nil || *a.PropertyID != *b.PropertyID || c.PropertyID == nil || *c.PropertyID == *a.PropertyID {
		t.Fatal("routing")
	}
	id, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: c.ID, Amount: 4000, PaidOn: "2025-02-01"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.AttachReceipt(ctx, id, "receipt.pdf", demoPDF("receipt")); e != nil {
		t.Fatal(e)
	}
	// Also move a property-only document.
	unlinked, _, e := s.ImportDocument(ctx, "unlinked.pdf", demoPDF("unlinked"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: unlinked, PropertyID: c.PropertyID}); e != nil {
		t.Fatal(e)
	}
	if e = s.MergeProperties(ctx, *c.PropertyID, *a.PropertyID); e != nil {
		t.Fatal(e)
	}
	d := route("future", "00004", "г. Примерск, ул. Новая, 42, кв. 105", false)
	if d.PropertyID == nil || *d.PropertyID != *a.PropertyID {
		t.Fatal("alias not reused")
	}
	cat, _ := s.Catalog(ctx)
	if len(cat.Properties) != 2 || len(cat.Accounts) != 4 {
		t.Fatal("duplicate property/account")
	}
	for _, p := range cat.Properties {
		if p.ID == *c.PropertyID && (p.Active || p.MergedInto == nil || *p.MergedInto != *a.PropertyID) {
			t.Fatal("merge marker")
		}
	}
	docs, _ := s.Documents(ctx)
	for _, x := range docs {
		if x.ID == c.ID || x.ID == unlinked {
			if x.PropertyID == nil || *x.PropertyID != *a.PropertyID {
				t.Fatal("history not moved")
			}
		}
	}
	pay, _ := s.Payments(ctx)
	if len(pay) != 1 || pay[0].ID != id || pay[0].AccountID != *c.AccountID {
		t.Fatal("payment changed")
	}
	if _, _, _, e = s.ReceiptBytes(ctx, id); e != nil {
		t.Fatal("receipt lost")
	}
	bad := route("conflict", "00005", "г. Примерск, ул. Новая, 42, кв. 105", true)
	if bad.AccountID != nil || bad.Confirmed {
		t.Fatal("conflict auto linked")
	}
	revision := route("revision", "00001", "г. Примерск, ул. Тестовая, 42, 105", false)
	if revision.AccountID == nil || *revision.AccountID != *a.AccountID || revision.Preferred {
		t.Fatal("revision identity")
	}
	if _, e = s.AddPayment(ctx, domain.PaymentInput{DocumentID: revision.ID, Amount: 100, PaidOn: "2025-02-01"}); e == nil {
		t.Fatal("ambiguous revision payment")
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: revision.ID}); e != nil {
		t.Fatal(e)
	}
	if e = s.RecognizeAndRoute(ctx, revision.ID, revision.Recognition, revision.QR, revision.DetectedAddress); e != nil {
		t.Fatal(e)
	}
	docs, _ = s.Documents(ctx)
	if docs[0].AccountID != nil {
		t.Fatal("manual unlink overwritten")
	}
}
func TestUpgradeV6Automation(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range migrationFiles[:6] {
		b, e := migrations.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'0001'); INSERT INTO documents(id,sha256,original_name,size,imported_at,source,account_id,period,amount,confirmed) VALUES(1,printf('%064d',0),'demo.pdf',1,'2025-01-01','manual',1,'2025-01',10000,1); INSERT INTO payments(document_id,account_id,period,amount,paid_on,created_at) VALUES(1,1,'2025-01',100,'2025-01-01','2025-01-01'); PRAGMA user_version=6"); e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	docs, e := s.Documents(context.Background())
	if e != nil || len(docs) != 1 || docs[0].ConfirmationSource != "manual" || !docs[0].Confirmed {
		t.Fatal("migration", e)
	}
	pay, e := s.Payments(context.Background())
	if e != nil || len(pay) != 1 {
		t.Fatal("migration payments", e)
	}
}

func TestRetryOldDraftWithManualProperty(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Apartment", Address: "Тестовая 42, квартира 105", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "old.pdf", demoPDF("old"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, Period: "2025-01"}); e != nil {
		t.Fatal(e)
	}
	amount := int64(10000)
	r := domain.Recognition{Status: "recognized", Provider: "residentid", Account: "00001", Period: "2025-01", Amount: &amount}
	q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: "ST00012|Name=Resident ID|PersAcc=00001|PaymPeriod=012025|Sum=10000|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"}})
	address := "г. Примерск, ул. Тестовая, д. 42, кв. 105"
	if e = s.RecognizeAndRoute(ctx, id, r, q, address); e != nil {
		t.Fatal(e)
	}
	docs, _ := s.Documents(ctx)
	if docs[0].AccountID != nil {
		t.Fatal("silent override")
	}
	if e = s.RetryDraftRouting(ctx, id, r, q, address); e != nil {
		t.Fatal(e)
	}
	docs, _ = s.Documents(ctx)
	d := docs[0]
	if !d.Confirmed || d.AccountID == nil || d.PropertyID == nil || *d.PropertyID != p {
		t.Fatal("retry not linked")
	}
	cat, _ := s.Catalog(ctx)
	if len(cat.Properties) != 1 || len(cat.Accounts) != 1 || len(cat.Properties[0].Aliases) != 1 {
		t.Fatal("retry duplicated property")
	}
	// Confirmed values stay protected even if explicit retry is invoked.
	r.Period = "2025-02"
	if e = s.RetryDraftRouting(ctx, id, r, q, address); e != nil {
		t.Fatal(e)
	}
	docs, _ = s.Documents(ctx)
	if docs[0].Period != "2025-01" || !docs[0].Confirmed {
		t.Fatal("confirmed overwritten")
	}
}

func TestRecognizeBundleRollback(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, _, err := s.ImportDocument(ctx, "fixture.pdf", demoPDF("atomic bundle"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveMeters(ctx, id, []recognition.MeterReading{{Resource: "fixture", Previous: "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("CREATE TRIGGER reject_meter BEFORE UPDATE ON meter_documents BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	r := domain.Recognition{Status: "unknown"}
	q := domain.QRAnalysis{Status: "not_found"}
	newer := []recognition.MeterReading{{Resource: "fixture", Previous: "2"}}
	if err = s.RecognizeBundle(ctx, id, r, q, "", false, newer, true); err == nil {
		t.Fatal("expected failure")
	}
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 1 || docs[0].Recognition.Status != "pending" {
		t.Fatal("recognition changed", err)
	}
	meters, err := s.MeterDocuments(ctx)
	if err != nil || len(meters) != 1 || len(meters[0].Readings) != 1 || meters[0].Readings[0].Previous != "1" {
		t.Fatal("readings changed", err)
	}
	if _, err = s.db.Exec("DROP TRIGGER reject_meter"); err != nil {
		t.Fatal(err)
	}
	if err = s.RecognizeBundle(ctx, id, r, q, "", false, newer, true); err != nil {
		t.Fatal(err)
	}
	meters, err = s.MeterDocuments(ctx)
	if err != nil || len(meters) != 1 || len(meters[0].Readings) != 1 || meters[0].Readings[0].Previous != "2" {
		t.Fatal("readings not committed", err)
	}
}
