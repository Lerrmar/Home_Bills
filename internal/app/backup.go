package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"time"
)

func (s *Service) Backup(path string) error {
	return BackupContext(context.Background(), s, path)
}

// BackupContext lets the native worker cancel waiting and copying on exit.
func BackupContext(parent context.Context, s *Service, path string) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	for !s.watchMu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer s.watchMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if e := s.repo.Backup(ctx, path); e != nil {
		return errors.New("Не удалось сохранить копию. Выберите новый локальный файл и проверьте свободное место")
	}
	return nil
}
func (s *Service) Restore(path, confirmation string) (string, error) {
	if s.repo == nil || confirmation != "ВОССТАНОВИТЬ" {
		return "", errors.New("Восстановление требует подтверждения")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	safety, e := s.repo.Restore(ctx, path)
	if e != nil {
		return "", errors.New("Копия не восстановлена. Проверьте формат, целостность и свободное место. Текущая база не заменена")
	}
	s.watcher = importer.Watcher{}
	return safety, nil
}
