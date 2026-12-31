package app

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
)

func (s *Service) GetDocuments() ([]domain.Document, error) {
	if s.repo == nil {
		return nil, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	d, err := s.repo.Documents(ctx)
	if err != nil {
		return nil, errors.New("Не удалось прочитать архив")
	}
	return d, nil
}

// ImportPaths is the shared ingestion path for native file/folder dialogs and drag & drop.
func (s *Service) ImportPaths(paths []string) (domain.ImportReport, error) {
	r := domain.ImportReport{Items: []domain.ImportItem{}}
	if s.repo == nil {
		return r, errors.New("Локальная база недоступна")
	}
	if len(paths) > domain.MaxImportFiles {
		paths = paths[:domain.MaxImportFiles]
		r.Truncated = true
	}
	for _, path := range paths {
		item := domain.ImportItem{Name: importer.DisplayName(path), Status: "error"}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		data, err := importer.ReadPDF(ctx, path)
		if err != nil {
			item.Message = err.Error()
			r.Add(item)
			cancel()
			continue
		}
		id, duplicate, err := s.repo.ImportDocument(ctx, item.Name, data)
		cancel()
		if err != nil {
			item.Message = "Не удалось сохранить PDF в локальном архиве"
		} else {
			item.DocumentID = id
			if duplicate {
				item.Status = "duplicate"
				item.Message = "Уже в архиве"
			} else {
				item.Status = "added"
				item.Message = "Добавлен, требуется проверка и привязка"
			}
		}
		r.Add(item)
	}
	return r, nil
}
func (s *Service) ImportFolder(path string) (domain.ImportReport, error) {
	paths, truncated, err := importer.FolderPDFs(path)
	if err != nil {
		return domain.ImportReport{}, errors.New("Не удалось прочитать выбранную папку")
	}
	r, err := s.ImportPaths(paths)
	r.Truncated = r.Truncated || truncated
	return r, err
}

func (s *Service) PreviewDocument(id int64) (string, error) {
	if s.repo == nil {
		return "", errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, err := s.repo.DocumentBytes(ctx, id)
	if err != nil {
		return "", errors.New("Не удалось прочитать оригинал или нарушена его целостность")
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
func (s *Service) LinkDocument(l domain.DocumentLink) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.repo.LinkDocument(ctx, l)
	if err == nil {
		return nil
	}
	if errors.Is(err, domain.ErrDocumentLink) || errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrDocumentHasPayments) {
		return err
	}
	return errors.New("Не удалось сохранить привязку")
}
func (s *Service) SetDocumentActive(id int64, active bool) error {
	if id <= 0 {
		return domain.ErrNotFound
	}
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SetDocumentActive(ctx, id, active); err != nil {
		return errors.New("Не удалось изменить состояние документа")
	}
	return nil
}

func (s *Service) RecognizeDocument(id int64, text string) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SaveRecognition(ctx, id, recognition.Parse(text)); err != nil {
		return errors.New("Не удалось сохранить результат распознавания")
	}
	return nil
}

// DecodeQRImage is a local-only bridge for bounded PNG pages rendered by PDF.js.
func (s *Service) DecodeQRImage(encoded string) ([]string, error) {
	r, err := paymentqr.DecodePNG(encoded)
	if err != nil {
		return nil, errors.New("Не удалось разобрать изображение QR")
	}
	return r, nil
}
func (s *Service) RecognizeDocumentQR(id int64, text, status string, codes []domain.QRInput) error {
	if s.repo == nil {
		return errors.New("Локальная база недоступна")
	}
	if status != "scanned" && status != "partial" && status != "error" {
		return errors.New("Неизвестный статус сканирования")
	}
	if len(codes) > paymentqr.MaxCodes {
		return errors.New("Слишком много QR")
	}
	r := recognition.Parse(text)
	q := paymentqr.Analyze(r, status, codes)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SaveRecognitionQR(ctx, id, r, q); err != nil {
		return errors.New("Не удалось сохранить результаты распознавания")
	}
	return nil
}
