package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
)

type propertyMatch struct {
	id      int64
	address string
	active  bool
}

func matchingProperties(ctx context.Context, tx *sql.Tx, key string) ([]propertyMatch, error) {
	out := []propertyMatch{}
	if key == "" {
		return out, nil
	}
	var aliasID int64
	err := tx.QueryRowContext(ctx, "SELECT property_id FROM property_aliases WHERE address_key=?", key).Scan(&aliasID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	err = readRows(ctx, tx, "SELECT id,address,active FROM properties WHERE merged_into IS NULL", func(r *sql.Rows) error {
		var p propertyMatch
		if e := r.Scan(&p.id, &p.address, &p.active); e != nil {
			return e
		}
		if p.id == aliasID || domain.AddressKey(p.address) == key {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// RecognizeAndRoute persists recognition and routing in one transaction. Explicit
// user decisions, even an intentional unlink, are never overwritten.
func (s *Store) RecognizeAndRoute(ctx context.Context, id int64, r domain.Recognition, q domain.QRAnalysis, address string) error {
	return s.recognizeAndRoute(ctx, id, r, q, address, false, nil, false)
}
func (s *Store) RetryDraftRouting(ctx context.Context, id int64, r domain.Recognition, q domain.QRAnalysis, address string) error {
	return s.recognizeAndRoute(ctx, id, r, q, address, true, nil, false)
}
func (s *Store) RecognizeBundle(ctx context.Context, id int64, r domain.Recognition, q domain.QRAnalysis, address string, retry bool, meters []recognition.MeterReading, saveMeters bool) error {
	return s.recognizeAndRoute(ctx, id, r, q, address, retry, meters, saveMeters)
}
func (s *Store) recognizeAndRoute(ctx context.Context, id int64, r domain.Recognition, q domain.QRAnalysis, address string, retry bool, meters []recognition.MeterReading, saveMeters bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	raw, e := json.Marshal(q)
	if e != nil {
		return e
	}
	var active, manual, confirmed bool
	var oldAccount, oldProperty, oldAmount, oldAccrued *int64
	var oldPeriod string
	var oldSource string
	if e = tx.QueryRowContext(ctx, "SELECT active,manual_link,confirmed,account_id,period,confirmation_source,property_id,amount,accrued FROM documents WHERE id=?", id).Scan(&active, &manual, &confirmed, &oldAccount, &oldPeriod, &oldSource, &oldProperty, &oldAmount, &oldAccrued); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE documents SET recognition_status=?,detected_provider=?,detected_account=?,detected_period=?,detected_amount=?,detected_accrued=?,qr_json=?,detected_address=? WHERE id=?", r.Status, r.Provider, r.Account, r.Period, r.Amount, r.Accrued, string(raw), address, id); e != nil {
		return e
	}
	if saveMeters {
		data, e := json.Marshal(meters)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO meter_documents(document_id,readings) VALUES(?,?) ON CONFLICT(document_id) DO UPDATE SET readings=excluded.readings", id, string(data)); e != nil {
			return e
		}
	}
	finish := func(status string) error {
		if _, e := tx.ExecContext(ctx, "UPDATE documents SET auto_status=? WHERE id=?", status, id); e != nil {
			return e
		}
		return tx.Commit()
	}
	if !active || (manual && !retry) {
		return tx.Commit()
	}
	if retry {
		if confirmed {
			return tx.Commit()
		}
		var history int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM payments WHERE document_id=?", id).Scan(&history); e != nil {
			return e
		}
		if history > 0 {
			return finish("Есть история платежей — привязка сохранена")
		}
	}
	// Previously bound/confirmed automatic invoices are not silently moved or changed.
	if oldAccount != nil && (!retry || confirmed) {
		if oldSource == "automatic" || oldSource == "automatic_zero" {
			return finish("Автоматически сопоставлено; повторная сверка не меняет сохранённые поля")
		}
		return finish("ЛС уже сопоставлен; проверьте поля вручную")
	}
	if confirmed {
		return tx.Commit()
	}
	d := q.Suggestion
	if d.Provider == "" || d.Account == "" || len(q.Warnings) > 0 || q.Status == "partial" || q.Status == "error" {
		switch {
		case len(q.Warnings) > 0:
			return finish("Расхождение текста и QR — откройте оригинал и сверьте предупреждения")
		case q.Status == "error" || q.Status == "partial":
			return finish("PDF проверен не полностью — повторите распознавание или проверьте оригинал")
		case d.Provider == "":
			return finish("Поставщик не распознан — выберите вручную")
		default:
			return finish("Лицевой счёт не распознан — выберите вручную")
		}
	}
	if retry && ((oldPeriod != "" && oldPeriod != d.Period) || (oldAmount != nil && (d.Amount == nil || *oldAmount != *d.Amount)) || (oldAccrued != nil && (d.Accrued == nil || *oldAccrued != *d.Accrued))) {
		return finish("Распознанные поля отличаются от ранее введённых — проверьте вручную")
	}
	var providerID int64
	var providerActive bool
	e = tx.QueryRowContext(ctx, "SELECT id,active FROM providers WHERE code=?", d.Provider).Scan(&providerID, &providerActive)
	if errors.Is(e, sql.ErrNoRows) || !providerActive && e == nil {
		return finish("Поставщик неизвестен или в архиве")
	}
	if e != nil {
		return e
	}
	key := domain.AddressKey(address)
	lookupKey := key
	if lookupKey == "" && address != "" {
		lookupKey = "raw:" + strings.ToLower(address)
	}
	matches, e := matchingProperties(ctx, tx, lookupKey)
	if e != nil {
		return e
	}
	if len(matches) > 1 {
		return finish("Несколько объектов с этим адресом — объедините их вручную")
	}
	if len(matches) == 1 && !matches[0].active {
		return finish("Объект в архиве")
	}
	type acct struct {
		id, property int64
		active       bool
	}
	accounts := []acct{}
	rows, e := tx.QueryContext(ctx, "SELECT a.id,a.property_id,a.active AND p.active FROM accounts a JOIN properties p ON p.id=a.property_id WHERE a.provider_id=? AND a.external_account_number=?", providerID, d.Account)
	if e != nil {
		return e
	}
	for rows.Next() {
		var a acct
		if e = rows.Scan(&a.id, &a.property, &a.active); e != nil {
			rows.Close()
			return e
		}
		accounts = append(accounts, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(accounts) > 1 {
		return finish("Несколько ЛС одного поставщика — выберите вручную")
	}
	// Explicit retry uses the previously selected property/account as a constraint.
	if retry && oldAccount != nil {
		if len(accounts) != 1 || accounts[0].id != *oldAccount {
			return finish("Ранее выбранный ЛС отличается от распознанного — проверьте вручную")
		}
		pid := accounts[0].property
		oldProperty = &pid
	}
	if retry && oldProperty != nil {
		var p propertyMatch
		if e = tx.QueryRowContext(ctx, "SELECT id,address,active FROM properties WHERE id=? AND merged_into IS NULL", *oldProperty).Scan(&p.id, &p.address, &p.active); e != nil {
			return e
		}
		if !p.active {
			return finish("Ранее выбранный объект в архиве")
		}
		if len(matches) == 1 && matches[0].id != p.id {
			return finish("Адрес относится к другому объекту — объедините объекты или проверьте привязку")
		}
		if key != "" {
			if k := domain.AddressKey(p.address); k != "" && k != key && len(matches) == 0 {
				return finish("Адрес отличается от ранее выбранного объекта")
			}
			if len(matches) == 0 {
				var knownAliases int
				if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM property_aliases WHERE property_id=? AND address_key NOT LIKE 'raw:%'", p.id).Scan(&knownAliases); e != nil {
					return e
				}
				if knownAliases > 0 {
					return finish("Адрес отличается от уже запомненного адреса — проверьте объект")
				}
				// The user's explicit previous property and retry authorize a complete alias,
				// but only when no other property matches. Save it after account validation.
				matches = []propertyMatch{p}
			}
		} else if len(matches) == 0 {
			matches = []propertyMatch{p}
		}
	}
	var aid, pid int64
	if len(accounts) == 1 {
		a := accounts[0]
		if !a.active {
			return finish("ЛС в архиве")
		}
		if len(matches) == 1 && matches[0].id != a.property {
			return finish("Адрес и существующий ЛС указывают на разные объекты")
		}
		if key != "" && len(matches) == 0 {
			var existing string
			if e = tx.QueryRowContext(ctx, "SELECT address FROM properties WHERE id=?", a.property).Scan(&existing); e != nil {
				return e
			}
			if k := domain.AddressKey(existing); k != "" && k != key {
				return finish("Новый адрес существующего ЛС — проверьте объект")
			}
		}
		aid, pid = a.id, a.property
	} else {
		if key == "" && len(matches) == 0 {
			return finish("Адрес неполный — создайте или выберите объект вручную")
		}
		if len(matches) == 1 {
			pid = matches[0].id
		} else {
			name := address
			if rr := []rune(name); len(rr) > 120 {
				name = string(rr[:120])
			}
			p := domain.Property{Name: name, Address: address, Active: true}
			if p.Normalize() != nil {
				return finish("Некорректный адрес")
			}
			res, e := tx.ExecContext(ctx, "INSERT INTO properties(name,address,active) VALUES(?,?,1)", p.Name, p.Address)
			if e != nil {
				return e
			}
			pid, e = res.LastInsertId()
			if e != nil {
				return e
			}
		}
		a := domain.Account{PropertyID: pid, ProviderID: providerID, Number: d.Account, Active: true}
		if a.Normalize() != nil {
			return errors.New("invalid recognized account")
		}
		res, e := tx.ExecContext(ctx, "INSERT INTO accounts(property_id,provider_id,external_account_number) VALUES(?,?,?)", pid, providerID, a.Number)
		if e != nil {
			return e
		}
		aid, e = res.LastInsertId()
		if e != nil {
			return e
		}
	}
	// Cross-check independently read fields. No inference of payment from a QR.
	auto := false
	count := 0
	for _, c := range q.Codes {
		if c.Format != "ST00012" {
			continue
		}
		count++
		auto = q.Status == "found" && len(q.Warnings) == 0 && len(c.Issues) == 0 && c.Raw != "" && r.Provider == c.Provider && r.Account == c.Account && r.Period != "" && r.Period == c.Period && r.Amount != nil && c.Amount != nil && *r.Amount == *c.Amount && c.Fields["personalacc"] != "" && c.Fields["bic"] != "" && c.Fields["payeeinn"] != ""
	}
	auto = auto && count == 1
	zeroAuto := r.Provider == "rtk" && r.ZeroBalanceVerified && d.Provider == r.Provider && d.Account == r.Account && d.Period == r.Period && r.Amount != nil && *r.Amount == 0 && r.Accrued != nil && d.Amount != nil && *d.Amount == 0 && d.Accrued != nil && *d.Accrued == *r.Accrued && q.Status == "not_found" && len(q.Codes) == 0 && len(q.Warnings) == 0 && key != ""
	status, source := "ЛС сопоставлен; проверьте сумму и период", ""
	if auto {
		status, source = "Автоматически сопоставлено и сверено по тексту и QR", "automatic"
	} else if zeroAuto {
		auto = true
		status, source = "Нулевая сумма РТК: сверен текст и баланс; платёжного QR нет", "automatic_zero"
	} else if d.Amount == nil || d.Period == "" {
		status = "Не распознаны сумма к оплате или расчётный период — проверьте PDF"
	} else if q.Status == "not_found" {
		status = "Платёжный QR не найден; текст и баланс недостаточны для автоподтверждения — проверьте PDF"
	}
	if retry && oldProperty != nil && pid == *oldProperty && key != "" {
		if _, e = tx.ExecContext(ctx, "INSERT INTO property_aliases(address_key,address,property_id) VALUES(?,?,?) ON CONFLICT(address_key) DO NOTHING", key, address, pid); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE documents SET account_id=?,property_id=NULL,period=?,amount=?,accrued=?,confirmed=?,confirmation_source=? WHERE id=?", aid, d.Period, d.Amount, d.Accrued, auto, source, id); e != nil {
		return e
	}
	return finish(status)
}

// MergeProperties performs an explicit, irreversible (except backup) relocation
// of account ownership, not a merge of accounts or payment operations.
func (s *Store) MergeProperties(ctx context.Context, source, target int64) error {
	if source <= 0 || target <= 0 || source == target {
		return errors.New("Выберите два разных объекта")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var src, dst string
	for id, out := range map[int64]*string{source: &src, target: &dst} {
		if e = tx.QueryRowContext(ctx, "SELECT address FROM properties WHERE id=? AND active=1 AND merged_into IS NULL", id).Scan(out); e != nil {
			return errors.New("Оба объекта должны быть действующими")
		}
	}
	for _, address := range []string{src, dst} {
		key := domain.AddressKey(address)
		if key == "" {
			continue
		}
		matches, e := matchingProperties(ctx, tx, key)
		if e != nil {
			return e
		}
		for _, p := range matches {
			if p.id != source && p.id != target {
				return errors.New("Адрес также относится к третьему объекту — сначала устраните неоднозначность")
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO property_aliases(address_key,address,property_id) VALUES(?,?,?) ON CONFLICT(address_key) DO UPDATE SET property_id=excluded.property_id", key, address, target); e != nil {
			return e
		}
	}
	// Keep even non-normalizable alternatives as display-only history; they are
	// never used for matching until a complete address is supplied.
	if domain.AddressKey(src) == "" && strings.TrimSpace(src) != "" {
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO property_aliases(address_key,address,property_id) VALUES(?,?,?)", "raw:"+strings.ToLower(src), src, target); e != nil {
			return e
		}
	}
	for _, stmt := range []string{
		"UPDATE property_aliases SET property_id=? WHERE property_id=?",
		"UPDATE accounts SET property_id=? WHERE property_id=?",
		"UPDATE documents SET property_id=? WHERE property_id=?",
		"UPDATE properties SET merged_into=? WHERE merged_into=?",
		"UPDATE properties SET active=0,merged_into=? WHERE id=?",
	} {
		if _, e = tx.ExecContext(ctx, stmt, target, source); e != nil {
			return e
		}
	}
	return tx.Commit()
}
