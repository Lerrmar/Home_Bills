package storage

import (
	"context"
	"database/sql"
	"github.com/Lerrmar/Home_Bills/internal/analytics"
)

func (s *Store) Analytics(ctx context.Context, f analytics.Filter) (analytics.Report, error) {
	if e := f.Validate(); e != nil {
		return analytics.Report{}, e
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return analytics.Report{}, e
	}
	defer tx.Rollback()
	var in analytics.Input
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM documents WHERE active=1 AND (account_id IS NULL OR period='') AND (period='' OR period BETWEEN ? AND ?)", f.From, f.To).Scan(&in.Unassigned); e != nil {
		return analytics.Report{}, e
	}
	e = readRows(ctx, tx, `SELECT a.id,a.property_id,a.provider_id,p.name,v.name,a.external_account_number,a.label,a.active AND p.active AND v.active FROM accounts a JOIN properties p ON p.id=a.property_id JOIN providers v ON v.id=a.provider_id ORDER BY a.id`, func(r *sql.Rows) error {
		var a analytics.Account
		if e := r.Scan(&a.ID, &a.PropertyID, &a.ProviderID, &a.Property, &a.Provider, &a.Number, &a.Service, &a.Active); e != nil {
			return e
		}
		in.Accounts = append(in.Accounts, a)
		return nil
	})
	if e != nil {
		return analytics.Report{}, e
	}
	e = readRows(ctx, tx, `SELECT account_id,period,active,confirmed,preferred,accrued,amount FROM documents WHERE account_id IS NOT NULL AND period<>'' AND active=1`, func(r *sql.Rows) error {
		var b analytics.Bill
		if e := r.Scan(&b.Account, &b.Period, &b.Active, &b.Confirmed, &b.Preferred, &b.Accrued, &b.Payable); e != nil {
			return e
		}
		in.Bills = append(in.Bills, b)
		return nil
	})
	if e != nil {
		return analytics.Report{}, e
	}
	e = readRows(ctx, tx, `SELECT account_id,period,paid_on,amount FROM payments WHERE voided_at='' ORDER BY id`, func(r *sql.Rows) error {
		var p analytics.Paid
		if e := r.Scan(&p.Account, &p.Period, &p.Date, &p.Amount); e != nil {
			return e
		}
		in.Payments = append(in.Payments, p)
		return nil
	})
	if e != nil {
		return analytics.Report{}, e
	}
	if e = tx.Commit(); e != nil {
		return analytics.Report{}, e
	}
	return analytics.Build(f, in)
}
