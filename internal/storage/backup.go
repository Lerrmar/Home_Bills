package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
)

const BackupExtension = ".homebills"

func validBackupPath(path string) bool {
	return importer.LocalPath(path) && strings.EqualFold(filepath.Ext(path), BackupExtension)
}
func vacuum(ctx context.Context, c *sql.Conn, path string) error {
	// VACUUM INTO is a consistent snapshot, including a committed WAL if any.
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		os.Remove(path)
		return e
	}
	if _, e = c.ExecContext(ctx, "VACUUM INTO ?", path); e != nil {
		os.Remove(path)
		return e
	}
	f, e = os.OpenFile(path, os.O_RDWR, 0600)
	if e != nil {
		os.Remove(path)
		return e
	}
	e = f.Sync()
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(path)
	}
	return e
}
func (s *Store) Backup(ctx context.Context, path string) error {
	return s.BackupProgress(ctx, path, nil)
}

type copyProgress struct {
	w        io.Writer
	n, total int64
	report   func(string, int64, int64)
}

func (p *copyProgress) Write(b []byte) (int, error) {
	n, e := p.w.Write(b)
	p.n += int64(n)
	if p.report != nil {
		p.report("backup-copy", p.n, p.total)
	}
	return n, e
}

func (s *Store) BackupProgress(ctx context.Context, path string, report func(string, int64, int64)) error {
	if report != nil {
		report("backup-snapshot", 0, 0)
	}
	if !validBackupPath(path) || importer.WatchDirectory(filepath.Dir(path)) != nil {
		return errors.New("Выберите новый локальный файл .homebills")
	}
	dir, e := os.MkdirTemp(s.dir, "backup-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, "snapshot")
	c, e := s.db.Conn(ctx)
	if e != nil {
		return e
	}
	e = vacuum(ctx, c, snapshot)
	c.Close()
	if e != nil {
		return e
	}
	info, e := os.Stat(snapshot)
	if e != nil {
		return e
	}
	if report != nil {
		report("backup-copy", 0, info.Size())
	}
	return importer.WriteNewFileAtomic(path, func(w io.Writer) error {
		return importer.CopyStableFile(ctx, snapshot, &copyProgress{w: w, total: info.Size(), report: report})
	})
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func schema(ctx context.Context, c queryer, name string, omitMeters bool) (string, error) {
	filter := ""
	if omitMeters {
		filter = " WHERE tbl_name<>'meter_documents'"
	}
	rows, e := c.QueryContext(ctx, "SELECT type,name,tbl_name,coalesce(sql,'') FROM "+name+".sqlite_master"+filter+" ORDER BY type,name")
	if e != nil {
		return "", e
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var t, n, table, sqlText string
		if e = rows.Scan(&t, &n, &table, &sqlText); e != nil {
			return "", e
		}
		fmt.Fprintf(&b, "%q%q%q%q\n", t, n, table, sqlText)
	}
	return b.String(), rows.Err()
}
func noRows(ctx context.Context, c queryer, q string) error {
	rows, e := c.QueryContext(ctx, q)
	if e != nil {
		return e
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("Несогласованная резервная копия")
	}
	return rows.Err()
}
func validateBackup(ctx context.Context, c *sql.Conn) error {
	var version int
	if e := c.QueryRowContext(ctx, "PRAGMA restore.user_version").Scan(&version); e != nil || version != SchemaVersion && version != 9 {
		return errors.New("Неподдерживаемая версия резервной копии")
	}
	actual, e := schema(ctx, c, "restore", false)
	if e != nil {
		return e
	}
	expected, e := schema(ctx, c, "main", version == 9)
	if e != nil || actual != expected {
		return errors.New("Неизвестная структура резервной копии")
	}
	rows, e := c.QueryContext(ctx, "PRAGMA restore.integrity_check")
	if e != nil {
		return e
	}
	count := 0
	for rows.Next() {
		var line string
		if e = rows.Scan(&line); e != nil || line != "ok" {
			rows.Close()
			return errors.New("Повреждённая резервная копия")
		}
		count++
	}
	e = rows.Err()
	rows.Close()
	if e != nil || count != 1 {
		return errors.New("Не удалось проверить резервную копию")
	}
	if e = noRows(ctx, c, "PRAGMA restore.foreign_key_check"); e != nil {
		return e
	}
	for _, q := range []string{
		"SELECT 1 WHERE (SELECT count(*) FROM restore.preferences)!=1 OR (SELECT count(*) FROM restore.folder_watch)!=1",
		"SELECT 1 FROM restore.documents WHERE preferred=1 AND active=0",
		"SELECT 1 FROM restore.documents d LEFT JOIN restore.document_blobs b ON d.id=b.document_id WHERE b.document_id IS NULL",
		"SELECT 1 FROM restore.payments p JOIN restore.documents d ON d.id=p.document_id WHERE (p.account_id<>coalesce(d.account_id,0) OR p.period<>d.period) AND p.voided_at='' ",
		"SELECT 1 FROM restore.folder_seen f JOIN restore.documents d ON f.document_id=d.id WHERE f.sha256<>d.sha256",
		"SELECT 1 FROM restore.payment_receipts r JOIN restore.payments p ON p.id=r.payment_id WHERE p.voided_at='' GROUP BY r.sha256 HAVING count(*)>1",
	} {
		if e = noRows(ctx, c, q); e != nil {
			return e
		}
	}
	// Schema constraints cannot enforce calendar dates or all domain invariants.
	if e = readRowsConn(ctx, c, `SELECT d.id,coalesce(a.property_id,d.property_id),d.account_id,d.period,d.amount,d.accrued,d.confirmed,d.preferred,d.detected_period,d.detected_amount,d.detected_accrued FROM restore.documents d LEFT JOIN restore.accounts a ON a.id=d.account_id`, func(r *sql.Rows) error {
		var l domain.DocumentLink
		var detected string
		var amount, accrued *int64
		if e := r.Scan(&l.ID, &l.PropertyID, &l.AccountID, &l.Period, &l.Amount, &l.Accrued, &l.Confirmed, &l.Preferred, &detected, &amount, &accrued); e != nil {
			return e
		}
		if l.Validate() != nil || (domain.Preferences{Theme: "system", Period: detected}).Validate() != nil {
			return errors.New("Некорректный период или состояние квитанции в копии")
		}
		for _, v := range []*int64{amount, accrued} {
			if v != nil && (*v < -domain.MaxAmount || *v > domain.MaxAmount) {
				return errors.New("Некорректная сумма в копии")
			}
		}
		return nil
	}); e != nil {
		return e
	}
	if e = readRowsConn(ctx, c, `SELECT document_id,amount,paid_on,period,reference,note,voided_at,void_reason FROM restore.payments`, func(r *sql.Rows) error {
		var p domain.PaymentInput
		var period, voided, reason string
		if e := r.Scan(&p.DocumentID, &p.Amount, &p.PaidOn, &period, &p.Reference, &p.Note, &voided, &reason); e != nil {
			return e
		}
		// Do not reject historic valid payments solely because the current clock has moved backwards.
		date, e := time.Parse("2006-01-02", p.PaidOn)
		if e != nil || date.Year() < 1 || date.Format("2006-01-02") != p.PaidOn || p.Amount <= 0 || p.Amount > domain.MaxAmount || period == "" || (domain.Preferences{Theme: "system", Period: period}).Validate() != nil {
			return errors.New("Некорректный период, дата или сумма платежа в копии")
		}
		if voided != "" {
			if _, e := time.Parse(time.RFC3339, voided); e != nil || domain.ValidateVoidReason(&reason) != nil {
				return errors.New("Некорректная отмена платежа в копии")
			}
		} else if reason != "" {
			return errors.New("Некорректное состояние платежа в копии")
		}
		return nil
	}); e != nil {
		return e
	}
	if e = noRows(ctx, c, `SELECT 1 FROM restore.payments WHERE voided_at='' GROUP BY account_id,period HAVING sum(amount)>999999999999`); e != nil {
		return e
	}
	var prefs domain.Preferences
	if e = c.QueryRowContext(ctx, "SELECT theme,period FROM restore.preferences WHERE id=1").Scan(&prefs.Theme, &prefs.Period); e != nil || prefs.Validate() != nil {
		return errors.New("Некорректные настройки")
	}
	if e = readRowsConn(ctx, c, "SELECT qr_json FROM restore.documents", func(r *sql.Rows) error {
		var raw string
		var qr domain.QRAnalysis
		if e := r.Scan(&raw); e != nil {
			return e
		}
		if len(raw) > 2<<20 {
			return errors.New("Слишком большой QR")
		}
		if e := json.Unmarshal([]byte(raw), &qr); e != nil {
			return e
		}
		return qr.NormalizeQR()
	}); e != nil {
		return e
	}
	if e = readRowsConn(ctx, c, "SELECT start_period FROM restore.reminder_rules", func(r *sql.Rows) error {
		var p string
		if e := r.Scan(&p); e != nil {
			return e
		}
		t, e := time.Parse("2006-01", p)
		if e != nil || t.Year() < 1 || t.Format("2006-01") != p {
			return errors.New("Некорректный период правила")
		}
		return nil
	}); e != nil {
		return e
	}
	if version == SchemaVersion {
		if e = readRowsConn(ctx, c, "SELECT readings FROM restore.meter_documents", func(r *sql.Rows) error {
			var raw string
			var values []recognition.MeterReading
			if e := r.Scan(&raw); e != nil {
				return e
			}
			if len(raw) > 65536 {
				return errors.New("Слишком много показаний")
			}
			if e := json.Unmarshal([]byte(raw), &values); e != nil {
				return e
			}
			if len(values) > 100 {
				return errors.New("Слишком много показаний")
			}
			for _, v := range values {
				if v.Meter == "" || v.Resource == "" {
					return errors.New("Некорректные показания")
				}
			}
			return nil
		}); e != nil {
			return e
		}
	}
	// Verify each original/receipt using bounded one-row reads, no PDF parsing or execution.
	for _, q := range []string{"SELECT d.sha256,d.size,b.content,'original.pdf','application/pdf' FROM restore.documents d JOIN restore.document_blobs b ON d.id=b.document_id", "SELECT sha256,size,content,original_name,mime FROM restore.payment_receipts"} {
		rows, e = c.QueryContext(ctx, q)
		if e != nil {
			return e
		}
		for rows.Next() {
			var digest, name, mime string
			var size int
			var data []byte
			if e = rows.Scan(&digest, &size, &data, &name, &mime); e != nil {
				rows.Close()
				return e
			}
			h := sha256.Sum256(data)
			kind, validation := importer.CheckReceipt(name, data)
			if size != len(data) || hex.EncodeToString(h[:]) != digest || validation != nil || kind != mime {
				rows.Close()
				return errors.New("Нарушена целостность PDF или чека")
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	return nil
}

// Restore copies only known table data, never schema or triggers from the input.
// An automatic pre-restore snapshot is created before the transaction. Existing
// DB connections and the file itself remain in place; rollback is atomic.
func (s *Store) Restore(ctx context.Context, path string) (string, error) {
	return s.RestoreChecked(ctx, path, "")
}

// RestoreChecked binds the explicit preview to the exact snapshot being restored.
func (s *Store) RestoreChecked(ctx context.Context, path, digest string) (string, error) {
	if !validBackupPath(path) {
		return "", errors.New("Выберите файл .homebills")
	}
	dir, e := os.MkdirTemp(s.dir, "restore-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	candidate := filepath.Join(dir, "candidate")
	h := sha256.New()
	if e = importer.WriteNewFile(candidate, func(w io.Writer) error { return importer.CopyStableFile(ctx, path, io.MultiWriter(w, h)) }); e != nil {
		return "", e
	}
	if digest != "" && hex.EncodeToString(h.Sum(nil)) != digest {
		return "", errors.New("Копия изменилась после предварительной проверки")
	}
	c, e := s.db.Conn(ctx)
	if e != nil {
		return "", e
	}
	defer c.Close()
	if _, e = c.ExecContext(ctx, "ATTACH DATABASE ? AS restore", candidate); e != nil {
		return "", e
	}
	defer c.ExecContext(context.Background(), "DETACH DATABASE restore")
	if e = validateBackup(ctx, c); e != nil {
		return "", e
	}
	safety := filepath.Join(s.dir, "before-restore-"+time.Now().UTC().Format("20060102-150405.000000000")+BackupExtension)
	safetyTemp := filepath.Join(dir, "safety-snapshot")
	if e = vacuum(ctx, c, safetyTemp); e == nil {
		e = importer.WriteNewFileAtomic(safety, func(w io.Writer) error { return importer.CopyStableFile(ctx, safetyTemp, w) })
	}
	if e != nil {
		return "", errors.New("Не удалось создать страховочную копию; восстановление отменено")
	}
	tx, e := c.BeginTx(ctx, nil)
	if e != nil {
		return safety, e
	}
	defer tx.Rollback()
	for _, q := range []string{
		"PRAGMA defer_foreign_keys=ON",
		"DELETE FROM meter_documents", "DELETE FROM notifications", "DELETE FROM reminder_rules", "DELETE FROM folder_seen", "DELETE FROM payment_receipts", "DELETE FROM payments", "DELETE FROM document_blobs", "DELETE FROM documents", "DELETE FROM accounts", "DELETE FROM property_aliases", "UPDATE properties SET merged_into=NULL", "DELETE FROM properties", "DELETE FROM providers", "DELETE FROM folder_watch", "DELETE FROM preferences",
	} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return safety, e
		}
	}
	for _, table := range []string{"preferences", "properties", "providers", "accounts", "property_aliases", "documents", "document_blobs", "payments", "payment_receipts", "folder_seen", "folder_watch", "reminder_rules"} {
		if _, e = tx.ExecContext(ctx, "INSERT INTO main."+table+" SELECT * FROM restore."+table); e != nil {
			return safety, e
		}
	}
	var sourceVersion int
	if e = tx.QueryRowContext(ctx, "PRAGMA restore.user_version").Scan(&sourceVersion); e != nil {
		return safety, e
	}
	if sourceVersion == SchemaVersion {
		if _, e = tx.ExecContext(ctx, "INSERT INTO main.meter_documents SELECT * FROM restore.meter_documents"); e != nil {
			return safety, e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM main.notifications"); e != nil {
		return safety, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO main.notifications SELECT * FROM restore.notifications"); e != nil {
		return safety, e
	}
	// Explicitly disable folder polling after restore: prevent immediately
	// reimporting documents intentionally absent from an older snapshot.
	if _, e = tx.ExecContext(ctx, "UPDATE main.folder_watch SET enabled=0"); e != nil {
		return safety, e
	}
	if e = noRows(ctx, tx, "PRAGMA main.foreign_key_check"); e != nil {
		return safety, e
	}
	if e = tx.Commit(); e != nil {
		return safety, e
	}
	return safety, nil
}

func readRowsConn(ctx context.Context, c *sql.Conn, q string, read func(*sql.Rows) error) error {
	rows, e := c.QueryContext(ctx, q)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		if e = read(rows); e != nil {
			return e
		}
	}
	return rows.Err()
}

// BackupPreview contains only counts, schema and the digest of the selected
// snapshot. It validates the same invariants as Restore without changing data.
type BackupPreview struct {
	Schema     int    `json:"schema"`
	Properties int    `json:"properties"`
	Accounts   int    `json:"accounts"`
	Documents  int    `json:"documents"`
	Payments   int    `json:"payments"`
	Meters     int    `json:"meters"`
	Receipts   int    `json:"receipts"`
	Digest     string `json:"-"`
}

func (s *Store) InspectBackup(ctx context.Context, path string) (BackupPreview, error) {
	var result BackupPreview
	if !validBackupPath(path) {
		return result, errors.New("Выберите .homebills")
	}
	dir, e := os.MkdirTemp(s.dir, "inspect-")
	if e != nil {
		return result, e
	}
	defer os.RemoveAll(dir)
	candidate := filepath.Join(dir, "candidate")
	h := sha256.New()
	e = importer.WriteNewFile(candidate, func(w io.Writer) error { return importer.CopyStableFile(ctx, path, io.MultiWriter(w, h)) })
	if e != nil {
		return result, e
	}
	c, e := s.db.Conn(ctx)
	if e != nil {
		return result, e
	}
	defer c.Close()
	if _, e = c.ExecContext(ctx, "ATTACH DATABASE ? AS restore", candidate); e != nil {
		return result, e
	}
	defer c.ExecContext(context.Background(), "DETACH DATABASE restore")
	if e = validateBackup(ctx, c); e != nil {
		return result, e
	}
	if e = c.QueryRowContext(ctx, "PRAGMA restore.user_version").Scan(&result.Schema); e != nil {
		return result, e
	}
	for t, n := range map[string]*int{"properties": &result.Properties, "accounts": &result.Accounts, "documents": &result.Documents, "payments": &result.Payments, "payment_receipts": &result.Receipts} {
		if e = c.QueryRowContext(ctx, "SELECT count(*) FROM restore."+t).Scan(n); e != nil {
			return result, e
		}
	}
	if result.Schema == SchemaVersion {
		if e = c.QueryRowContext(ctx, "SELECT count(*) FROM restore.meter_documents").Scan(&result.Meters); e != nil {
			return result, e
		}
	}
	result.Digest = hex.EncodeToString(h.Sum(nil))
	return result, nil
}
