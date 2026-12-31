package app

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"time"
)

func paymentError(err error) error {
	if err == nil {
		return nil
	}
	for _, e := range []error{domain.ErrPaymentTarget, domain.ErrPaymentDuplicate, domain.ErrPaymentReference, domain.ErrPaymentExcess, domain.ErrPaymentVoided, domain.ErrReceiptExists, domain.ErrNotFound, importer.ErrReceiptFormat, importer.ErrRead} {
		if errors.Is(err, e) {
			return e
		}
	}
	return errors.New("Не удалось сохранить данные платежа")
}
func (s *Service) GetPayments() ([]domain.Payment, error) {
	if s.repo == nil {
		return nil, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := s.repo.Payments(ctx)
	if err != nil {
		return nil, errors.New("Не удалось прочитать историю платежей")
	}
	return p, nil
}
func (s *Service) AddPayment(p domain.PaymentInput) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	if s.repo == nil {
		return 0, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := s.repo.AddPayment(ctx, p)
	return id, paymentError(err)
}
func (s *Service) VoidPayment(id int64, reason string) error {
	if err := domain.ValidateVoidReason(&reason); err != nil {
		return err
	}
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return paymentError(s.repo.VoidPayment(ctx, id, reason))
}
func (s *Service) AttachReceiptPath(id int64, path string) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	data, _, err := importer.ReadReceipt(ctx, path)
	if err != nil {
		return paymentError(err)
	}
	return paymentError(s.repo.AttachReceipt(ctx, id, path, data))
}
func (s *Service) ReadReceipt(id int64) (domain.Receipt, error) {
	if s.repo == nil {
		return domain.Receipt{}, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	n, m, b, err := s.repo.ReceiptBytes(ctx, id)
	if err != nil {
		return domain.Receipt{}, errors.New("Чек недоступен или повреждён")
	}
	return domain.Receipt{Name: n, MIME: m, Data: base64.StdEncoding.EncodeToString(b)}, nil
}
