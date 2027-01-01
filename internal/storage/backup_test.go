package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestTransferPreviewExactBytesAcrossProfiles(t *testing.T) {
	ctx := context.Background()
	source, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	dest, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer dest.Close()
	p, e := source.SaveProperty(ctx, domain.Property{Name: "Synthetic transfer", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := source.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "00001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	pdf := demoPDF("transfer")
	id, _, e := source.ImportDocument(ctx, "demo.pdf", pdf)
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(10000)
	if e = source.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &amount, Accrued: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	if _, e = source.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2026-02-02"}); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.homebills")
	if e = source.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	preview, e := dest.InspectBackup(ctx, path)
	if e != nil || preview.Documents != 1 || preview.Accounts != 1 || preview.Payments != 1 || preview.Schema != SchemaVersion || preview.Digest == "" {
		t.Fatal(preview, e)
	}
	if rows, e := dest.Documents(ctx); e != nil || len(rows) != 0 {
		t.Fatal("preview modified target")
	}
	// Replace with a different valid snapshot; exact previously previewed digest must fail.
	if _, e = source.SaveProperty(ctx, domain.Property{Name: "Other synthetic", Active: true}); e != nil {
		t.Fatal(e)
	}
	replacement := filepath.Join(t.TempDir(), "replacement.homebills")
	if e = source.Backup(ctx, replacement); e != nil {
		t.Fatal(e)
	}
	if _, e = dest.RestoreChecked(ctx, replacement, preview.Digest); e == nil {
		t.Fatal("accepted different snapshot")
	}
	if rows, e := dest.Documents(ctx); e != nil || len(rows) != 0 {
		t.Fatal("changed target")
	}
	safety, e := dest.RestoreChecked(ctx, path, preview.Digest)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(safety); e != nil {
		t.Fatal(e)
	}
	if got, e := dest.DocumentBytes(ctx, id); e != nil || !bytes.Equal(got, pdf) {
		t.Fatal("original not restored", e)
	}
	if got, e := dest.Payments(ctx); e != nil || len(got) != 1 || got[0].Amount != 3000 {
		t.Fatal("payment not restored", e)
	}
	if w, e := dest.WatchSettings(ctx); e != nil || w.Enabled {
		t.Fatal("watch enabled", e)
	}
}

func TestBackupProgress(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	path := filepath.Join(t.TempDir(), "synthetic.homebills")
	var last, total int64
	var snapshots int
	if e = s.BackupProgress(context.Background(), path, func(stage string, n, size int64) {
		switch stage {
		case "backup-snapshot":
			snapshots++
			if n != 0 || size != 0 {
				t.Fatal("invented snapshot progress")
			}
		case "backup-copy":
			if n < last || n > size || size <= 0 {
				t.Fatal("invalid progress")
			}
			last = n
			total = size
		default:
			t.Fatal("unexpected stage")
		}
	}); e != nil {
		t.Fatal(e)
	}
	f, e := os.Stat(path)
	if e != nil || snapshots != 1 || last != total || last != f.Size() {
		t.Fatal("backup progress does not match file")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled := filepath.Join(t.TempDir(), "cancelled.homebills")
	if s.BackupProgress(ctx, cancelled, nil) == nil {
		t.Fatal("cancelled backup accepted")
	}
	if _, e = os.Stat(cancelled); !os.IsNotExist(e) {
		t.Fatal("partial backup retained")
	}
}

func TestBackupRejectsConsistentHashInvalidAttachments(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("synthetic"))
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	bad := []byte("synthetic invalid PDF")
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE documents SET sha256=?,size=?", fmt.Sprintf("%x", sha256.Sum256(bad)), len(bad)); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE document_blobs SET content=?", bad); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = s.InspectBackup(ctx, path); e == nil {
		t.Fatal("preview accepted invalid PDF")
	}
	if _, e = s.Restore(ctx, path); e == nil {
		t.Fatal("restore accepted invalid PDF")
	}
	if b, e := s.DocumentBytes(ctx, id); e != nil || !bytes.Equal(b, demoPDF("synthetic")) {
		t.Fatal("original changed", e)
	}
}
func TestBackupCrashDoesNotPublish(t *testing.T) {
	if path := os.Getenv("HB_AUDIT_BACKUP_DEST"); path != "" {
		s, e := Open(os.Getenv("HB_AUDIT_BACKUP_DB"))
		if e != nil {
			os.Exit(81)
		}
		_ = s.BackupProgress(context.Background(), path, func(stage string, n, total int64) {
			if stage == "backup-copy" && n > 0 && n < total {
				os.Exit(82)
			}
		})
		os.Exit(83)
	}
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 150; i++ {
		if _, _, e = s.ImportDocument(context.Background(), "demo.pdf", demoPDF(fmt.Sprint(i)+strings.Repeat("x", 1300))); e != nil {
			t.Fatal(e)
		}
	}
	s.Close()
	dest := filepath.Join(t.TempDir(), "crash.homebills")
	cmd := exec.Command(os.Args[0], "-test.run=^TestBackupCrashDoesNotPublish$")
	cmd.Env = append(os.Environ(), "HB_AUDIT_BACKUP_DEST="+dest, "HB_AUDIT_BACKUP_DB="+dir)
	if e = cmd.Run(); e == nil || cmd.ProcessState.ExitCode() != 82 {
		t.Fatal("expected interruption", e)
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("partial final file", e)
	}
}
func TestBackupRejectsConsistentHashInvalidReceipt(t *testing.T) {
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
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "00001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("synthetic original"))
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(10000)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	pay, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-02"})
	if e != nil {
		t.Fatal(e)
	}
	original := demoPDF("receipt")
	if e = s.AttachReceipt(ctx, pay, "receipt.pdf", original); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	bad := []byte("synthetic invalid image")
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE payment_receipts SET sha256=?,size=?,content=?,original_name='invalid.png',mime='image/png'", fmt.Sprintf("%x", sha256.Sum256(bad)), len(bad), bad); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = s.InspectBackup(ctx, path); e == nil {
		t.Fatal("preview accepted invalid image")
	}
	if _, e = s.Restore(ctx, path); e == nil {
		t.Fatal("restore accepted invalid image")
	}
	if _, _, b, e := s.ReceiptBytes(ctx, pay); e != nil || !bytes.Equal(b, original) {
		t.Fatal("receipt changed", e)
	}
}
