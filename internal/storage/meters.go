package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
)

type MeterDocument struct {
	ID         int64                      `json:"id"`
	PropertyID *int64                     `json:"propertyId"`
	AccountID  *int64                     `json:"accountId"`
	Period     string                     `json:"period"`
	Property   string                     `json:"property"`
	Account    string                     `json:"account"`
	Provider   string                     `json:"provider"`
	Name       string                     `json:"name"`
	Scanned    bool                       `json:"scanned"`
	Selected   bool                       `json:"selected"`
	Readings   []recognition.MeterReading `json:"readings"`
}

func (s *Store) SaveMeters(ctx context.Context, id int64, readings []recognition.MeterReading) error {
	data, e := json.Marshal(readings)
	if e != nil {
		return e
	}
	_, e = s.db.ExecContext(ctx, "INSERT INTO meter_documents(document_id,readings) VALUES(?,?) ON CONFLICT(document_id) DO UPDATE SET readings=excluded.readings", id, string(data))
	return e
}
func (s *Store) MeterDocuments(ctx context.Context) ([]MeterDocument, error) {
	out := []MeterDocument{}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	e = readRows(ctx, tx, `SELECT d.id,d.account_id,coalesce(a.property_id,d.property_id),d.period,coalesce(p.name,''),coalesce(a.external_account_number,''),coalesce(v.name,''),d.original_name,m.readings,
 d.confirmed AND d.period<>'' AND d.account_id IS NOT NULL AND (d.preferred OR NOT EXISTS(SELECT 1 FROM documents x WHERE x.active=1 AND x.account_id=d.account_id AND x.period=d.period AND x.id<>d.id))
 FROM documents d LEFT JOIN meter_documents m ON m.document_id=d.id LEFT JOIN accounts a ON a.id=d.account_id LEFT JOIN properties p ON p.id=coalesce(a.property_id,d.property_id) LEFT JOIN providers v ON v.id=a.provider_id WHERE d.active=1 ORDER BY d.period DESC,d.id DESC`, func(r *sql.Rows) error {
		var d MeterDocument
		var data sql.NullString
		if e := r.Scan(&d.ID, &d.AccountID, &d.PropertyID, &d.Period, &d.Property, &d.Account, &d.Provider, &d.Name, &data, &d.Selected); e != nil {
			return e
		}
		d.Scanned = data.Valid
		d.Readings = []recognition.MeterReading{}
		if data.Valid {
			if e := json.Unmarshal([]byte(data.String), &d.Readings); e != nil {
				return e
			}
		}
		out = append(out, d)
		return nil
	})
	return out, e
}
