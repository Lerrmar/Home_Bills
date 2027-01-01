package storage

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrArchivedOnly    = errors.New("Удаление доступно только для архивной записи")
	ErrHasDependencies = errors.New("У записи есть связанные квитанции, счета или история платежей. Сначала удалите ненужные архивные связи; история платежей удаляется только при полном сбросе")
	ErrBuiltinProvider = errors.New("Встроенного поставщика нельзя удалить: он нужен для распознавания. Его можно оставить в архиве")
)

// Reset removes all application data, reinstates the built-in catalog and defaults,
// but leaves the schema intact. Original imported files outside SQLite are untouched.
func (s *Store) Reset(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		"DELETE FROM notifications", "DELETE FROM reminder_rules", "DELETE FROM folder_seen", "UPDATE folder_watch SET enabled=0,folder='',interval_seconds=60 WHERE id=1", "DELETE FROM payment_receipts", "DELETE FROM payments", "DELETE FROM document_blobs", "DELETE FROM documents",
		"DELETE FROM accounts", "DELETE FROM property_aliases", "UPDATE properties SET merged_into=NULL", "DELETE FROM properties", "DELETE FROM providers",
		"INSERT INTO providers(code,name,name_key,website) VALUES ('residentid','Resident ID','resident id','https://my.residentid.ru'),('epd47','ЕИРЦ ЛО','еирц ло','https://lk.epd47.ru'),('rtk','РТК СПб','ртк спб','https://lk.rtk.spb.ru'),('rks','РКС-энерго','ркс-энерго','https://lk.rks-energo.ru')",
		"UPDATE preferences SET theme='system',period='' WHERE id=1",
	} {
		if _, e = tx.ExecContext(ctx, stmt); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// DeleteArchived is intentionally non-cascading except for the deleted document's
// original blob and the deleted property's own aliases. Payment history prevents deletion.
func (s *Store) DeleteArchived(ctx context.Context, kind string, id int64) error {
	if id <= 0 {
		return errors.New("Некорректная запись")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	table := ""
	var checks []string
	switch kind {
	case "document":
		table = "documents"
		checks = []string{"SELECT count(*) FROM payments WHERE document_id=?"}
	case "account":
		table = "accounts"
		checks = []string{"SELECT count(*) FROM documents WHERE account_id=?", "SELECT count(*) FROM payments WHERE account_id=?"}
	case "property":
		table = "properties"
		checks = []string{"SELECT count(*) FROM accounts WHERE property_id=?", "SELECT count(*) FROM documents WHERE property_id=?", "SELECT count(*) FROM properties WHERE merged_into=?"}
	case "provider":
		table = "providers"
		checks = []string{"SELECT count(*) FROM accounts WHERE provider_id=?"}
	default:
		return errors.New("Неизвестный тип записи")
	}
	var active bool
	if e = tx.QueryRowContext(ctx, "SELECT active FROM "+table+" WHERE id=?", id).Scan(&active); errors.Is(e, sql.ErrNoRows) {
		return errors.New("Запись не найдена")
	} else if e != nil {
		return e
	}
	if active {
		return ErrArchivedOnly
	}
	if kind == "provider" {
		var code *string
		if e = tx.QueryRowContext(ctx, "SELECT code FROM providers WHERE id=?", id).Scan(&code); e != nil {
			return e
		}
		if code != nil && *code != "" {
			return ErrBuiltinProvider
		}
	}
	for _, q := range checks {
		var n int
		if e = tx.QueryRowContext(ctx, q, id).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return ErrHasDependencies
		}
	}
	if kind == "document" {
		if _, e = tx.ExecContext(ctx, "INSERT INTO folder_seen(sha256,document_id) SELECT sha256,id FROM documents WHERE id=? ON CONFLICT(sha256) DO NOTHING", id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM document_blobs WHERE document_id=?", id); e != nil {
			return e
		}
	}
	if kind == "property" {
		if _, e = tx.ExecContext(ctx, "DELETE FROM property_aliases WHERE property_id=?", id); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE id=?", id); e != nil {
		return e
	}
	return tx.Commit()
}
