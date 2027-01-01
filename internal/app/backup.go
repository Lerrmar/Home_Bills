package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"time"
)

func (s *Service) Backup(path string) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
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
