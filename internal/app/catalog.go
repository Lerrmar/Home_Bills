package app

import (
	"context"
	"errors"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func (s *Service) GetCatalog() (domain.Catalog, error) {
	if s.repo == nil {
		return domain.Catalog{}, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := s.repo.Catalog(ctx)
	if err != nil {
		return domain.Catalog{}, errors.New("Не удалось прочитать справочники")
	}
	return c, nil
}

func safeCatalogError(err error) error {
	for _, known := range []error{domain.ErrNotFound, domain.ErrDuplicate, domain.ErrInactiveParent, domain.ErrAccountHasDocuments, domain.ErrAccountHasPayments} {
		if errors.Is(err, known) {
			return known
		}
	}
	return errors.New("Не удалось сохранить запись")
}

func (s *Service) SaveProperty(p domain.Property) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	if s.repo == nil {
		return 0, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := s.repo.SaveProperty(ctx, p)
	if err != nil {
		return 0, safeCatalogError(err)
	}
	return id, nil
}
func (s *Service) SaveProvider(p domain.Provider) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	if s.repo == nil {
		return 0, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := s.repo.SaveProvider(ctx, p)
	if err != nil {
		return 0, safeCatalogError(err)
	}
	return id, nil
}
func (s *Service) SaveAccount(a domain.Account) (int64, error) {
	if err := a.Normalize(); err != nil {
		return 0, err
	}
	if s.repo == nil {
		return 0, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := s.repo.SaveAccount(ctx, a)
	if err != nil {
		return 0, safeCatalogError(err)
	}
	return id, nil
}

func (s *Service) MergeProperties(source, target int64) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.MergeProperties(ctx, source, target); err != nil {
		return errors.New("Не удалось объединить объекты: проверьте их состояние и отсутствие третьего совпадающего адреса")
	}
	return nil
}
