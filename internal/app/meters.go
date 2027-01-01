package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"time"
)

type meterRepo interface {
	SaveMeters(context.Context, int64, []recognition.MeterReading) error
	MeterDocuments(context.Context) ([]storage.MeterDocument, error)
}

func (s *Service) GetMeters() ([]storage.MeterDocument, error) {
	r, ok := s.repo.(meterRepo)
	if !ok {
		return nil, errors.New("Архив недоступен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return r.MeterDocuments(ctx)
}
func (s *Service) RecognizeMeters(id int64, text string) error {
	r, ok := s.repo.(meterRepo)
	if !ok || id <= 0 || len(text) > 800000 || text == "" {
		return errors.New("Текст PDF недоступен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return r.SaveMeters(ctx, id, recognition.ParseMeters(text))
}
