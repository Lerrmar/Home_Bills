package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func previousPeriod(now time.Time) string {
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0).Format("2006-01")
}
func (s *Store) SaveReminderRule(ctx context.Context, r domain.ReminderRule, now time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	// Only newly monitored periods are considered; editing an existing rule retains
	// its original start. Disabling both dates starts a fresh schedule next time.
	_, err := s.db.ExecContext(ctx, `INSERT INTO reminder_rules(account_id,expected_day,payment_day,lead_days,start_period) VALUES(?,?,?,?,?)
 ON CONFLICT(account_id) DO UPDATE SET expected_day=excluded.expected_day,payment_day=excluded.payment_day,lead_days=excluded.lead_days,
 start_period=CASE WHEN reminder_rules.expected_day=0 AND reminder_rules.payment_day=0 THEN excluded.start_period ELSE reminder_rules.start_period END`,
		r.AccountID, r.ExpectedDay, r.PaymentDay, r.LeadDays, previousPeriod(now))
	return err
}
func (s *Store) ReadNotification(ctx context.Context, key string, now time.Time) error {
	stamp := now.UTC().Format(time.RFC3339)
	if key == "" {
		_, err := s.db.ExecContext(ctx, "UPDATE notifications SET read_at=? WHERE read_at='' AND resolved_at=''", stamp)
		return err
	}
	_, err := s.db.ExecContext(ctx, "UPDATE notifications SET read_at=? WHERE key=? AND read_at=''", stamp, key)
	return err
}

type ruleAccount struct {
	domain.ReminderRule
	label  string
	active bool
}
type noticeDoc struct {
	hash, name, period, status string
	account                    sql.NullInt64
	amount                     sql.NullInt64
	confirmed, preferred       bool
}
type groupKey struct {
	account int64
	period  string
}
type candidate struct {
	key, kind, period, detail string
	account                   any
}

func nextMonthDay(period time.Time, day int) time.Time {
	month := period.AddDate(0, 1, 0)
	last := month.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, month.Location())
}

// RefreshNotifications reads one consistent SQLite snapshot, reconciles persistent
// notices, and returns both rules and history. No network or provider date inference.
func (s *Store) RefreshNotifications(ctx context.Context, now time.Time) (domain.NotificationState, error) {
	out := domain.NotificationState{Items: []domain.Notification{}, Rules: []domain.ReminderRule{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	stamp := now.UTC().Format(time.RFC3339)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	rows, err := tx.QueryContext(ctx, `SELECT r.account_id,r.expected_day,r.payment_day,r.lead_days,r.start_period,
 v.name||' · '||p.name||' · ЛС '||a.external_account_number||
 CASE WHEN a.namespace<>'' THEN ' · '||a.namespace ELSE '' END,
 a.active AND p.active AND v.active
 FROM reminder_rules r JOIN accounts a ON a.id=r.account_id JOIN properties p ON p.id=a.property_id JOIN providers v ON v.id=a.provider_id`)
	if err != nil {
		return out, err
	}
	rules := []ruleAccount{}
	for rows.Next() {
		var r ruleAccount
		if err = rows.Scan(&r.AccountID, &r.ExpectedDay, &r.PaymentDay, &r.LeadDays, &r.StartPeriod, &r.label, &r.active); err != nil {
			rows.Close()
			return out, err
		}
		rules = append(rules, r)
		out.Rules = append(out.Rules, r.ReminderRule)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = tx.QueryContext(ctx, `SELECT sha256,original_name,account_id,period,recognition_status,amount,confirmed,preferred FROM documents WHERE active=1`)
	if err != nil {
		return out, err
	}
	groups := map[groupKey][]noticeDoc{}
	desired := map[string]candidate{}
	for rows.Next() {
		var d noticeDoc
		if err = rows.Scan(&d.hash, &d.name, &d.account, &d.period, &d.status, &d.amount, &d.confirmed, &d.preferred); err != nil {
			rows.Close()
			return out, err
		}
		// A pending document is not a recognition failure; after processing any
		// unconfirmed result needs review, including conflicting and unknown values.
		if !d.confirmed && d.status != "pending" {
			c := candidate{key: "review:" + d.hash, kind: "review", period: d.period, detail: d.name + " · Проверьте распознавание и привязку"}
			desired[c.key] = c
		}
		if d.account.Valid && d.period != "" {
			k := groupKey{d.account.Int64, d.period}
			groups[k] = append(groups[k], d)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	rows, err = tx.QueryContext(ctx, "SELECT account_id,period,sum(amount) FROM payments WHERE voided_at='' GROUP BY account_id,period")
	if err != nil {
		return out, err
	}
	paid := map[groupKey]int64{}
	for rows.Next() {
		var k groupKey
		var amount int64
		if err = rows.Scan(&k.account, &k.period, &amount); err != nil {
			rows.Close()
			return out, err
		}
		paid[k] = amount
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	last := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	for _, r := range rules {
		if !r.active || (r.ExpectedDay == 0 && r.PaymentDay == 0) {
			continue
		}
		start, e := time.ParseInLocation("2006-01", r.StartPeriod, now.Location())
		if e != nil {
			return out, e
		}
		for period := start; !period.After(last); period = period.AddDate(0, 1, 0) {
			k := groupKey{r.AccountID, period.Format("2006-01")}
			docs := groups[k]
			suffix := fmt.Sprintf("%d:%s", r.AccountID, k.period)
			if r.ExpectedDay > 0 && len(docs) == 0 && !today.Before(nextMonthDay(period, r.ExpectedDay)) {
				c := candidate{key: "missing:" + suffix, kind: "missing", account: r.AccountID, period: k.period, detail: r.label + " · Нет привязанной квитанции к " + nextMonthDay(period, r.ExpectedDay).Format("02.01.2006")}
				desired[c.key] = c
			}
			if r.PaymentDay == 0 {
				continue
			}
			var selected *noticeDoc
			for i := range docs {
				d := &docs[i]
				if (len(docs) == 1 || d.preferred) && d.confirmed && d.amount.Valid {
					selected = d
					break
				}
			}
			if selected == nil || selected.amount.Int64 <= paid[k] {
				continue
			}
			due := nextMonthDay(period, r.PaymentDay)
			if today.Before(due.AddDate(0, 0, -r.LeadDays)) {
				continue
			}
			remaining := selected.amount.Int64 - paid[k]
			status := "Срок по вашей настройке "
			if today.After(due) {
				status = "Просрочено по вашей настройке "
			}
			c := candidate{key: "due:" + suffix, kind: "due", account: r.AccountID, period: k.period, detail: fmt.Sprintf("%s · %s%s · Осталось %d,%02d ₽ (ручной учёт)", r.label, status, due.Format("02.01.2006"), remaining/100, remaining%100)}
			desired[c.key] = c
		}
	}
	// New invoices are created by the import trigger, not by scanning history.
	if _, err = tx.ExecContext(ctx, `UPDATE notifications SET resolved_at=? WHERE kind='new' AND resolved_at='' AND NOT EXISTS(SELECT 1 FROM documents d WHERE d.active=1 AND d.sha256=substr(notifications.key,5) AND 'new:'||d.sha256=notifications.key)`, stamp); err != nil {
		return out, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT key FROM notifications WHERE kind<>'new' AND resolved_at=''")
	if err != nil {
		return out, err
	}
	resolved := []string{}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return out, err
		}
		if _, ok := desired[key]; !ok {
			resolved = append(resolved, key)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	for _, key := range resolved {
		if _, err = tx.ExecContext(ctx, "UPDATE notifications SET resolved_at=? WHERE key=?", stamp, key); err != nil {
			return out, err
		}
	}
	for _, c := range desired {
		// A resolved condition which genuinely recurs reopens once, unread. Mere
		// refresh and changes of remaining amount do not create or unread a notice.
		if _, err = tx.ExecContext(ctx, `INSERT INTO notifications(key,kind,account_id,period,detail,created_at) VALUES(?,?,?,?,?,?)
  ON CONFLICT(key) DO UPDATE SET detail=excluded.detail,period=excluded.period,
  read_at=CASE WHEN notifications.resolved_at<>'' THEN '' ELSE notifications.read_at END,resolved_at=''
  WHERE notifications.detail<>excluded.detail OR notifications.period<>excluded.period OR notifications.resolved_at<>''`,
			c.key, c.kind, c.account, c.period, c.detail, stamp); err != nil {
			return out, err
		}
	}
	rows, err = tx.QueryContext(ctx, "SELECT key,kind,period,detail,created_at,read_at,resolved_at FROM notifications ORDER BY resolved_at<>'',read_at<>'',created_at DESC,key")
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var n domain.Notification
		if err = rows.Scan(&n.Key, &n.Kind, &n.Period, &n.Detail, &n.CreatedAt, &n.ReadAt, &n.ResolvedAt); err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, n)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	return out, tx.Commit()
}
