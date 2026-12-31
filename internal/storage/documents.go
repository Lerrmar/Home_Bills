package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
)

// ImportDocument stores the original bytes and metadata atomically. No filesystem
// path is persisted and the database uniqueness constraint is the dedup authority.
func (s *Store) ImportDocument(ctx context.Context, name string, data []byte) (int64, bool, error) {
	return s.importDocument(ctx, name, data, false)
}
func (s *Store) importDocument(ctx context.Context, name string, data []byte, watched bool) (int64, bool, error) {
	if err := importer.CheckPDF(data); err != nil {
		return 0, false, err
	}
	hash := sha256.Sum256(data)
	digest := hex.EncodeToString(hash[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if watched {
		var remembered sql.NullInt64
		e := tx.QueryRowContext(ctx, "SELECT document_id FROM folder_seen WHERE sha256=?", digest).Scan(&remembered)
		if e == nil {
			return remembered.Int64, true, tx.Commit()
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return 0, false, e
		}
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO documents(sha256,original_name,size,imported_at,source) VALUES(?,?,?,?, 'manual') ON CONFLICT(sha256) DO NOTHING", digest, importer.DisplayName(name), len(data), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if n == 0 {
		var id int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM documents WHERE sha256=?", digest).Scan(&id); err != nil {
			return 0, false, err
		}
		if watched {
			if _, err = tx.ExecContext(ctx, "INSERT INTO folder_seen(sha256,document_id) VALUES(?,?)", digest, id); err != nil {
				return 0, false, err
			}
		}
		return id, true, tx.Commit()
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO document_blobs(document_id,content) VALUES(?,?)", id, data); err != nil {
		return 0, false, err
	}
	if watched {
		if _, err = tx.ExecContext(ctx, "INSERT INTO folder_seen(sha256,document_id) VALUES(?,?)", digest, id); err != nil {
			return 0, false, err
		}
	}
	return id, false, tx.Commit()
}
func (s *Store) Documents(ctx context.Context) ([]domain.Document, error) {
	out := []domain.Document{}
	rows, err := s.db.QueryContext(ctx, `SELECT d.id,d.sha256,d.original_name,d.size,d.imported_at,d.source,coalesce(a.property_id,d.property_id),d.account_id,d.period,d.active,d.recognition_status,d.detected_provider,d.detected_account,d.detected_period,d.detected_amount,d.detected_accrued,d.amount,d.accrued,d.confirmed,d.preferred,d.qr_json,d.confirmation_source,d.auto_status,d.detected_address FROM documents d LEFT JOIN accounts a ON a.id=d.account_id ORDER BY d.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d domain.Document
		var qrJSON string
		if err = rows.Scan(&d.ID, &d.SHA256, &d.OriginalName, &d.Size, &d.ImportedAt, &d.Source, &d.PropertyID, &d.AccountID, &d.Period, &d.Active, &d.Recognition.Status, &d.Recognition.Provider, &d.Recognition.Account, &d.Recognition.Period, &d.Recognition.Amount, &d.Recognition.Accrued, &d.Amount, &d.Accrued, &d.Confirmed, &d.Preferred, &qrJSON, &d.ConfirmationSource, &d.AutoStatus, &d.DetectedAddress); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(qrJSON), &d.QR); err != nil {
			return nil, err
		}
		if d.QR.Status == "pending" {
			d.QR.Suggestion = d.Recognition
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) DocumentBytes(ctx context.Context, id int64) ([]byte, error) {
	var data []byte
	var digest string
	var size int
	err := s.db.QueryRowContext(ctx, "SELECT b.content,d.sha256,d.size FROM documents d JOIN document_blobs b ON d.id=b.document_id WHERE d.id=?", id).Scan(&data, &digest, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(data)
	if len(data) != size || size > domain.MaxPDFBytes || hex.EncodeToString(hash[:]) != digest {
		return nil, errors.New("document integrity failure")
	}
	return data, nil
}
func (s *Store) LinkDocument(ctx context.Context, l domain.DocumentLink) error {
	if err := l.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldProperty, oldAccount *int64
	var activeDoc bool
	var oldPeriod string
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(a.property_id,d.property_id),d.account_id,d.active,d.period FROM documents d LEFT JOIN accounts a ON a.id=d.account_id WHERE d.id=?", l.ID).Scan(&oldProperty, &oldAccount, &activeDoc, &oldPeriod); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return err
	}
	same := func(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	if !same(oldAccount, l.AccountID) || oldPeriod != l.Period {
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM payments WHERE document_id=? AND voided_at=''", l.ID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return domain.ErrDocumentHasPayments
		}
	}
	if !same(oldProperty, l.PropertyID) || !same(oldAccount, l.AccountID) {
		if l.AccountID != nil {
			var property int64
			var active bool
			err = tx.QueryRowContext(ctx, "SELECT a.property_id,a.active AND p.active AND v.active FROM accounts a JOIN properties p ON p.id=a.property_id JOIN providers v ON v.id=a.provider_id WHERE a.id=?", *l.AccountID).Scan(&property, &active)
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrDocumentLink
			}
			if err != nil {
				return err
			}
			if property != *l.PropertyID || !active {
				return domain.ErrDocumentLink
			}
		} else if l.PropertyID != nil {
			var active bool
			err = tx.QueryRowContext(ctx, "SELECT active FROM properties WHERE id=?", *l.PropertyID).Scan(&active)
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrDocumentLink
			}
			if err != nil {
				return err
			}
			if !active {
				return domain.ErrDocumentLink
			}
		}
	}
	property := l.PropertyID
	if l.AccountID != nil {
		property = nil
	}
	if l.Preferred {
		if !activeDoc {
			return domain.ErrDocumentLink
		}
		if _, err = tx.ExecContext(ctx, "UPDATE documents SET preferred=0 WHERE account_id=? AND period=? AND id<>?", l.AccountID, l.Period, l.ID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE documents SET property_id=?,account_id=?,period=?,amount=?,accrued=?,confirmed=?,preferred=?,confirmation_source=CASE WHEN ? THEN 'manual' ELSE '' END,manual_link=1,auto_status='' WHERE id=?", property, l.AccountID, l.Period, l.Amount, l.Accrued, l.Confirmed, l.Preferred, l.Confirmed, l.ID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) SetDocumentActive(ctx context.Context, id int64, active bool) error {
	res, err := s.db.ExecContext(ctx, "UPDATE documents SET active=?,preferred=CASE WHEN ? THEN preferred ELSE 0 END WHERE id=?", active, active, id)
	_, err = resultID(res, err, id)
	return err
}

func (s *Store) SaveRecognition(ctx context.Context, id int64, r domain.Recognition) error {
	res, err := s.db.ExecContext(ctx, "UPDATE documents SET recognition_status=?,detected_provider=?,detected_account=?,detected_period=?,detected_amount=?,detected_accrued=? WHERE id=?", r.Status, r.Provider, r.Account, r.Period, r.Amount, r.Accrued, id)
	_, err = resultID(res, err, id)
	return err
}

func (s *Store) SaveRecognitionQR(ctx context.Context, id int64, r domain.Recognition, q domain.QRAnalysis) error {
	data, err := json.Marshal(q)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE documents SET recognition_status=?,detected_provider=?,detected_account=?,detected_period=?,detected_amount=?,detected_accrued=?,qr_json=? WHERE id=?", r.Status, r.Provider, r.Account, r.Period, r.Amount, r.Accrued, string(data), id)
	_, err = resultID(res, err, id)
	return err
}
