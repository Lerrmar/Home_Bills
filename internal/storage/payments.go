package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
)

func (s *Store) Payments(ctx context.Context) ([]domain.Payment, error) {
	return readPayments(ctx, s.db)
}
func readPayments(ctx context.Context, q queryer) ([]domain.Payment, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id,p.document_id,p.account_id,p.period,p.amount,p.paid_on,p.reference,p.note,p.created_at,p.voided_at,p.void_reason,coalesce(r.original_name,''),coalesce(r.size,0) FROM payments p LEFT JOIN payment_receipts r ON r.payment_id=p.id ORDER BY p.paid_on DESC,p.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Payment{}
	for rows.Next() {
		var p domain.Payment
		if err = rows.Scan(&p.ID, &p.DocumentID, &p.AccountID, &p.Period, &p.Amount, &p.PaidOn, &p.Reference, &p.Note, &p.CreatedAt, &p.VoidedAt, &p.VoidReason, &p.ReceiptName, &p.ReceiptSize); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) AddPayment(ctx context.Context, p domain.PaymentInput) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var account, amount int64
	var period string
	var preferred bool
	err = tx.QueryRowContext(ctx, `SELECT d.account_id,d.period,d.amount,d.preferred FROM documents d WHERE d.id=? AND d.active=1 AND d.confirmed=1 AND d.account_id IS NOT NULL AND d.period<>'' AND d.amount IS NOT NULL`, p.DocumentID).Scan(&account, &period, &amount, &preferred)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrPaymentTarget
	}
	if err != nil {
		return 0, err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM documents WHERE account_id=? AND period=? AND active=1", account, period).Scan(&count); err != nil {
		return 0, err
	}
	if count > 1 && !preferred {
		return 0, domain.ErrPaymentTarget
	}
	// A reference identifies a bank operation within this LS, even across months.
	if p.Reference != "" {
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM payments WHERE account_id=? AND reference=? AND voided_at=''", account, p.Reference).Scan(&count); err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, domain.ErrPaymentReference
		}
	}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM payments WHERE account_id=? AND paid_on=? AND amount=? AND voided_at='' AND (reference='' OR ?='')", account, p.PaidOn, p.Amount, p.Reference).Scan(&count); err != nil {
		return 0, err
	}
	if count > 0 && !p.AllowDuplicate {
		return 0, domain.ErrPaymentDuplicate
	}
	var paid int64
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(sum(amount),0) FROM payments WHERE account_id=? AND period=? AND voided_at=''", account, period).Scan(&paid); err != nil {
		return 0, err
	}
	if paid > domain.MaxAmount-p.Amount {
		return 0, errors.New("Сумма платежей за период превышает лимит")
	}
	if (amount <= 0 || p.Amount > amount-paid) && !p.AllowExcess {
		return 0, domain.ErrPaymentExcess
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO payments(document_id,account_id,period,amount,paid_on,reference,note,created_at) VALUES(?,?,?,?,?,?,?,?)", p.DocumentID, account, period, p.Amount, p.PaidOn, p.Reference, p.Note, time.Now().UTC().Format(time.RFC3339))
	id, err := resultID(res, err, 0)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func (s *Store) VoidPayment(ctx context.Context, id int64, reason string) error {
	if id <= 0 {
		return domain.ErrNotFound
	}
	if err := domain.ValidateVoidReason(&reason); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE payments SET voided_at=?,void_reason=? WHERE id=? AND voided_at=''", time.Now().UTC().Format(time.RFC3339), reason, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrPaymentVoided
	}
	return nil
}
func (s *Store) AttachReceipt(ctx context.Context, id int64, name string, data []byte) error {
	mime, err := importer.CheckReceipt(name, data)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(data)
	digest := hex.EncodeToString(hash[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var voided string
	if err = tx.QueryRowContext(ctx, "SELECT voided_at FROM payments WHERE id=?", id).Scan(&voided); errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	} else if err != nil {
		return err
	}
	if voided != "" {
		return domain.ErrPaymentVoided
	}
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM payment_receipts r JOIN payments p ON p.id=r.payment_id WHERE r.payment_id=? OR (r.sha256=? AND p.voided_at='')`, id, digest).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return domain.ErrReceiptExists
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO payment_receipts(payment_id,original_name,mime,sha256,size,content) VALUES(?,?,?,?,?,?)", id, importer.DisplayName(name), mime, digest, len(data), data); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) ReceiptBytes(ctx context.Context, id int64) (string, string, []byte, error) {
	var name, mime, digest string
	var size int
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT original_name,mime,sha256,size,content FROM payment_receipts WHERE payment_id=?", id).Scan(&name, &mime, &digest, &size, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, domain.ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	hash := sha256.Sum256(data)
	if len(data) != size || size > domain.MaxPDFBytes || hex.EncodeToString(hash[:]) != digest {
		return "", "", nil, errors.New("receipt integrity failure")
	}
	return name, mime, data, nil
}
