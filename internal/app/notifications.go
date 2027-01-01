package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"time"
)

func (s *Service) GetNotifications() (domain.NotificationState, error) {
	if s.repo == nil {
		return domain.NotificationState{}, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	n, err := s.repo.RefreshNotifications(ctx, time.Now())
	if err != nil {
		return n, errors.New("Не удалось обновить уведомления")
	}
	return n, nil
}
func (s *Service) SaveReminderRule(r domain.ReminderRule) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SaveReminderRule(ctx, r, time.Now()); err != nil {
		return errors.New("Не удалось сохранить сроки лицевого счёта")
	}
	return nil
}
func (s *Service) ReadNotification(key string) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.ReadNotification(ctx, key, time.Now()); err != nil {
		return errors.New("Не удалось сохранить отметку")
	}
	return nil
}
