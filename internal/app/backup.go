package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"time"
)

func (s *Service) Backup(path string) error {
	return BackupContext(context.Background(), s, path)
}

// BackupContext lets the native worker cancel waiting and copying on exit.
func BackupContext(parent context.Context, s *Service, path string) error {
	return BackupContextProgress(parent, s, path, nil)
}

func BackupContextProgress(parent context.Context, s *Service, path string, report func(string, int64, int64)) error {
	if report != nil {
		report("backup-wait", 0, 0)
	}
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
	var e error
	if repo, ok := s.repo.(*storage.Store); ok {
		e = repo.BackupProgress(ctx, path, report)
	} else {
		e = s.repo.Backup(ctx, path)
	}
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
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

// InspectTransfer and RestoreTransfer use the same validated local backup format.
func InspectTransfer(s *Service, path string) (storage.BackupPreview, error) {
	repo, ok := s.repo.(*storage.Store)
	if !ok {
		return storage.BackupPreview{}, errors.New("Локальная база недоступна")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	p, e := repo.InspectBackup(ctx, path)
	if e != nil {
		return storage.BackupPreview{}, errors.New("Не удалось проверить резервную копию")
	}
	return p, nil
}
func RestoreTransfer(s *Service, path, digest, confirmation string) (string, error) {
	repo, ok := s.repo.(*storage.Store)
	if !ok || digest == "" || confirmation != "ВОССТАНОВИТЬ" {
		return "", errors.New("Требуется проверенная копия и подтверждение")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	safety, e := repo.RestoreChecked(ctx, path, digest)
	if e != nil {
		return "", errors.New("Копия изменилась или не прошла проверку. Текущая база сохранена")
	}
	s.watcher = importer.Watcher{}
	return safety, nil
}
