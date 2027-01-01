package app

import (
	"context"
	"errors"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func (s *Service) ResetDatabase(confirmation string) error {
	if confirmation != "УДАЛИТЬ" {
		return errors.New("Введите УДАЛИТЬ для подтверждения")
	}
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if e := s.repo.Reset(ctx); e != nil {
		return errors.New("Не удалось сбросить базу. Данные не были частично удалены")
	}
	s.watcher = importer.Watcher{}
	return nil
}

func (s *Service) DeleteArchived(kind string, id int64) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	if id <= 0 {
		return errors.New("Некорректная запись")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e := s.repo.DeleteArchived(ctx, kind, id); e != nil {
		for _, known := range []error{storage.ErrArchivedOnly, storage.ErrHasDependencies, storage.ErrBuiltinProvider} {
			if errors.Is(e, known) {
				return known
			}
		}
		return errors.New("Не удалось удалить архивную запись")
	}
	return nil
}

func (s *Service) CheckIntegrity() error {
	r, ok := s.repo.(interface{ CheckIntegrity(context.Context) error })
	if !ok {
		return errors.New("База недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if e := r.CheckIntegrity(ctx); e != nil {
		return errors.New("Проверка целостности не пройдена или прервана. Сохраните имеющиеся копии; не сбрасывайте базу")
	}
	return nil
}
