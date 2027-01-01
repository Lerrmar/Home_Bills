package domain

import "errors"

type ReminderRule struct {
	AccountID   int64  `json:"accountId"`
	ExpectedDay int    `json:"expectedDay"`
	PaymentDay  int    `json:"paymentDay"`
	LeadDays    int    `json:"leadDays"`
	StartPeriod string `json:"startPeriod"`
}

func (r ReminderRule) Validate() error {
	if r.AccountID <= 0 || r.ExpectedDay < 0 || r.ExpectedDay > 31 || r.PaymentDay < 0 || r.PaymentDay > 31 || r.LeadDays < 0 || r.LeadDays > 14 {
		return errors.New("Укажите день от 1 до 31 (0 — отключено) и предупреждение от 0 до 14 дней")
	}
	return nil
}

type Notification struct {
	Key        string `json:"key"`
	Kind       string `json:"kind"`
	Detail     string `json:"detail"`
	Period     string `json:"period"`
	CreatedAt  string `json:"createdAt"`
	ReadAt     string `json:"readAt"`
	ResolvedAt string `json:"resolvedAt"`
}
type NotificationState struct {
	Items []Notification `json:"items"`
	Rules []ReminderRule `json:"rules"`
}
