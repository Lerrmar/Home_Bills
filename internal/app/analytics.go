package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"time"
)

func (s *Service) GetAnalytics(f analytics.Filter) (analytics.Report, error) {
	if s.repo == nil {
		return analytics.Report{}, errors.New("Локальная база недоступна")
	}
	if e := f.Validate(); e != nil {
		return analytics.Report{}, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, e := s.repo.Analytics(ctx, f)
	if e != nil {
		return r, errors.New("Не удалось построить отчёт. Проверьте период и сократите выборку")
	}
	return r, nil
}
