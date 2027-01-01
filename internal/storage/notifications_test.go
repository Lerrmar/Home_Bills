package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func at(s string) time.Time {
	t, e := time.Parse("2006-01-02", s)
	if e != nil {
		panic(e)
	}
	return t
}
func TestNotificationsLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	if _, e = s.db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'0001')"); e != nil {
		t.Fatal(e)
	}
	get := func(d string) domain.NotificationState {
		t.Helper()
		n, e := s.RefreshNotifications(ctx, at(d))
		if e != nil {
			t.Fatal(e)
		}
		return n
	}
	active := func(n domain.NotificationState, kind string) []domain.Notification {
		var result []domain.Notification
		for _, v := range n.Items {
			if v.Kind == kind && v.ResolvedAt == "" {
				result = append(result, v)
			}
		}
		return result
	}
	if n := get("2026-02-28"); len(n.Items) != 0 {
		t.Fatal(n)
	}
	if e = s.SaveReminderRule(ctx, domain.ReminderRule{AccountID: 1, ExpectedDay: 31, PaymentDay: 31, LeadDays: 3}, at("2026-02-01")); e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-02-27"), "missing"); len(n) != 0 {
		t.Fatal(n)
	}
	n := active(get("2026-02-28"), "missing")
	if len(n) != 1 || n[0].Period != "2026-01" {
		t.Fatal(n)
	}
	if e = s.ReadNotification(ctx, n[0].Key, at("2026-02-28")); e != nil {
		t.Fatal(e)
	}
	n = active(get("2026-02-28"), "missing")
	if len(n) != 1 || n[0].ReadAt == "" {
		t.Fatal(n)
	}
	id, dup, e := s.ImportDocument(ctx, "synthetic.pdf", demoPDF("notification"))
	if e != nil || dup {
		t.Fatal(id, dup, e)
	}
	nstate := get("2026-02-28")
	if len(active(nstate, "new")) != 1 || len(active(nstate, "review")) != 0 {
		t.Fatal(nstate)
	}
	if _, dup, e = s.ImportWatchedDocument(ctx, "copy.pdf", demoPDF("notification")); e != nil || !dup {
		t.Fatal(dup, e)
	}
	if e = s.RecognizeAndRoute(ctx, id, domain.Recognition{Status: "unknown"}, domain.QRAnalysis{Status: "error"}, ""); e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-02-28"), "review"); len(n) != 1 {
		t.Fatal(n)
	}
	if _, e = s.db.Exec("UPDATE documents SET account_id=1,period='2026-01',amount=10000,confirmed=1 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	nstate = get("2026-02-28")
	if len(active(nstate, "new")) != 1 || len(active(nstate, "review")) != 0 || len(active(nstate, "missing")) != 0 || len(active(nstate, "due")) != 1 {
		t.Fatal(nstate)
	}
	due := active(nstate, "due")[0]
	if e = s.ReadNotification(ctx, "", at("2026-02-28")); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 4000, PaidOn: "2026-02-28"}); e != nil {
		t.Fatal(e)
	}
	n = active(get("2026-02-28"), "due")
	if len(n) != 1 || n[0].Key != due.Key || n[0].ReadAt == "" {
		t.Fatal(n)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	n = active(get("2026-02-28"), "due")
	if len(n) != 1 || n[0].ReadAt == "" {
		t.Fatal(n)
	}
	pay, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 6000, PaidOn: "2026-02-28"})
	if e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-02-28"), "due"); len(n) != 0 {
		t.Fatal(n)
	}
	if e = s.VoidPayment(ctx, pay, "synthetic correction"); e != nil {
		t.Fatal(e)
	}
	n = active(get("2026-02-28"), "due")
	if len(n) != 1 || n[0].ReadAt != "" || n[0].Key != due.Key {
		t.Fatal(n)
	}
	// An ambiguous revision must not create a payable reminder.
	id2, _, e := s.ImportDocument(ctx, "revision.pdf", demoPDF("revision"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE documents SET account_id=1,period='2026-01' WHERE id=?", id2); e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-02-28"), "due"); len(n) != 0 {
		t.Fatal(n)
	}
	if _, e = s.db.Exec("UPDATE documents SET preferred=1 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-02-28"), "due"); len(n) != 1 {
		t.Fatal(n)
	}
	if _, e = s.db.Exec("UPDATE accounts SET active=0 WHERE id=1"); e != nil {
		t.Fatal(e)
	}
	if n := active(get("2026-03-31"), "missing"); len(n) != 0 {
		t.Fatal(n)
	}
	if n := active(get("2026-03-31"), "due"); len(n) != 0 {
		t.Fatal(n)
	}
	if e = s.Reset(ctx); e != nil {
		t.Fatal(e)
	}
	if n := get("2026-03-31"); len(n.Items)+len(n.Rules) != 0 {
		t.Fatal(n)
	}
	if p, e := s.WatchSettings(ctx); e != nil || p.IntervalSeconds != 60 {
		t.Fatal(p, e)
	}
}

func TestMigration8To9PreservesFolderAndDoesNotAnnounceOldPDF(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range migrationFiles[:8] {
		b, e := migrations.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("PRAGMA user_version=8; UPDATE folder_watch SET folder='synthetic',enabled=1"); e != nil {
		t.Fatal(e)
	}
	old := &Store{db: db}
	pdf := demoPDF("old")
	id, _, e := old.ImportWatchedDocument(ctx, "old.pdf", pdf)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'0001'); UPDATE documents SET account_id=1,period='2025-01',amount=10000,confirmed=1 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	pay, e := old.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 2000, PaidOn: "2025-02-01"})
	if e != nil {
		t.Fatal(e)
	}
	if e = old.AttachReceipt(ctx, pay, "receipt.pdf", demoPDF("receipt")); e != nil {
		t.Fatal(e)
	}
	old.Close()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.WatchSettings(ctx)
	if e != nil || p.Folder != "synthetic" || !p.Enabled || p.IntervalSeconds != 60 {
		t.Fatal(p, e)
	}
	if got, e := s.DocumentBytes(ctx, id); e != nil || string(got) != string(pdf) {
		t.Fatal(e)
	}
	if pp, e := s.Payments(ctx); e != nil || len(pp) != 1 || pp[0].Amount != 2000 {
		t.Fatal(pp, e)
	}
	if _, _, _, e = s.ReceiptBytes(ctx, pay); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RefreshNotifications(ctx, at("2026-01-01")); e != nil || len(n.Items) != 0 {
		t.Fatal(n, e)
	}
	if _, dup, e := s.ImportWatchedDocument(ctx, "copy.pdf", pdf); e != nil || !dup {
		t.Fatal(dup, e)
	}
	for _, v := range []int{30, 60, 300, 900} {
		p.IntervalSeconds = v
		if e = s.SaveWatchSettings(ctx, p); e != nil {
			t.Fatal(e)
		}
		if got, e := s.WatchSettings(ctx); e != nil || got != p {
			t.Fatal(got, e)
		}
	}
	p.IntervalSeconds = 5
	if e = s.SaveWatchSettings(ctx, p); e == nil {
		t.Fatal("invalid interval accepted")
	}
}
