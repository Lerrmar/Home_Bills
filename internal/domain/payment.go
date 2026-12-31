package domain

import (
	"errors"
	"time"
)

var (
	ErrPaymentTarget       = errors.New("Выберите действующую подтверждённую версию квитанции")
	ErrPaymentDuplicate    = errors.New("Возможный повтор платежа. Сверьте историю; одинаковую операцию с другим платежом можно подтвердить отдельно")
	ErrPaymentReference    = errors.New("Такой номер операции уже учтён для этого ЛС")
	ErrPaymentExcess       = errors.New("Сумма превышает остаток по квитанции. Подтвердите переплату явно")
	ErrPaymentVoided       = errors.New("Платёж уже отменён")
	ErrReceiptExists       = errors.New("Чек уже прикреплён к платежу или используется другой действующей записью")
	ErrAccountHasPayments  = errors.New("ЛС имеет историю платежей. Нельзя менять объект, поставщика, номер или раздел; создайте новый ЛС")
	ErrDocumentHasPayments = errors.New("По этой квитанции есть платежи. Перед сменой ЛС или периода отмените ошибочные записи")
)

type PaymentInput struct {
	DocumentID     int64  `json:"documentId"`
	Amount         int64  `json:"amount"`
	PaidOn         string `json:"paidOn"`
	Reference      string `json:"reference"`
	Note           string `json:"note"`
	AllowDuplicate bool   `json:"allowDuplicate"`
	AllowExcess    bool   `json:"allowExcess"`
}

func (p *PaymentInput) Normalize() error {
	if p.DocumentID <= 0 {
		return ErrPaymentTarget
	}
	if p.Amount <= 0 || p.Amount > MaxAmount {
		return errors.New("Введите положительную сумму платежа")
	}
	d, err := time.Parse("2006-01-02", p.PaidOn)
	if err != nil || d.Year() < 1 || d.Format("2006-01-02") != p.PaidOn || p.PaidOn > time.Now().Format("2006-01-02") {
		return errors.New("Укажите фактическую дату оплаты, не в будущем")
	}
	if !textField(&p.Reference, 120, false) || !textField(&p.Note, 500, false) {
		return errors.New("Номер операции — до 120 символов, примечание — до 500")
	}
	return nil
}

type Payment struct {
	ID          int64  `json:"id"`
	DocumentID  int64  `json:"documentId"`
	AccountID   int64  `json:"accountId"`
	Period      string `json:"period"`
	Amount      int64  `json:"amount"`
	PaidOn      string `json:"paidOn"`
	Reference   string `json:"reference"`
	Note        string `json:"note"`
	CreatedAt   string `json:"createdAt"`
	VoidedAt    string `json:"voidedAt"`
	VoidReason  string `json:"voidReason"`
	ReceiptName string `json:"receiptName"`
	ReceiptSize int64  `json:"receiptSize"`
}
type Receipt struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Data string `json:"data"`
}

func ValidateVoidReason(reason *string) error {
	if !textField(reason, 300, true) {
		return errors.New("Укажите причину отмены (до 300 символов)")
	}
	return nil
}
