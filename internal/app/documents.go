package app

import (
	"context"
	"encoding/base64"
	"errors"
	"maps"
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

// The list contains only QR comparison metadata. Details are read on demand.
func (s *Service) GetDocumentSummaries() ([]domain.Document, error) {
	if r, ok := s.repo.(interface {
		DocumentSummaries(context.Context) ([]domain.Document, error)
	}); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return r.DocumentSummaries(ctx)
	}
	return s.GetDocuments()
}
func (s *Service) GetDocumentQR(id int64) (domain.QRAnalysis, error) {
	if r, ok := s.repo.(interface {
		DocumentQR(context.Context, int64) (domain.QRAnalysis, error)
	}); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return r.DocumentQR(ctx, id)
	}
	return domain.QRAnalysis{}, errors.New("QR недоступен")
}

func (s *Service) GetBillingSnapshot() (domain.BillingSnapshot, error) {
	if r, ok := s.repo.(interface {
		BillingSnapshot(context.Context) (domain.BillingSnapshot, error)
	}); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return r.BillingSnapshot(ctx)
	}
	return domain.BillingSnapshot{}, errors.New("Архив недоступен")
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
	return s.recognizeQR(id, text, text, status, codes, false)
}
func (s *Service) RetryDraftQR(id int64, text, status string, codes []domain.QRInput) error {
	return s.recognizeQR(id, text, text, status, codes, true)
}
func (s *Service) RecognizeDocumentBundle(id int64, text, meterText, status string, codes []domain.QRInput, retry bool) error {
	return s.recognizeQR(id, text, meterText, status, codes, retry)
}
func (s *Service) recognizeQR(id int64, text, meterText, status string, codes []domain.QRInput, retry bool) error {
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
	address := recognition.PremisesAddress(text, r.Provider)
	for _, c := range q.Codes {
		if c.Format == "ST00012" && c.Fields["payeraddress"] != "" && len(q.Warnings) == 0 {
			qrAddress := domain.CleanAddress(c.Fields["payeraddress"])
			if a, b := domain.AddressKey(address), domain.AddressKey(qrAddress); a != "" && b != "" && a != b {
				q.Warnings = append(q.Warnings, "Расхождение: адрес плательщика в тексте и QR")
			} else if address == "" || (a == "" && b != "") {
				address = qrAddress
			}
		}
	}
	// Do not overwrite previously extracted meter data when extraction failed.
	if len(meterText) > 800000 {
		return errors.New("Слишком большой текст показаний")
	}
	if repo, ok := s.repo.(interface {
		RecognizeBundle(context.Context, int64, domain.Recognition, domain.QRAnalysis, string, bool, []recognition.MeterReading, bool) error
	}); ok {
		if e := repo.RecognizeBundle(ctx, id, r, q, address, retry, recognition.ParseMeters(meterText), meterText != ""); e != nil {
			return errors.New("Не удалось сохранить результаты распознавания")
		}
		return nil
	}
	route := s.repo.RecognizeAndRoute
	if retry {
		route = s.repo.RetryDraftRouting
	}
	if err := route(ctx, id, r, q, address); err != nil {
		return errors.New("Не удалось сохранить результаты распознавания")
	}
	if meterText != "" {
		if r, ok := s.repo.(meterRepo); ok {
			if e := r.SaveMeters(ctx, id, recognition.ParseMeters(meterText)); e != nil {
				return errors.New("Квитанция распознана, но не удалось сохранить показания")
			}
		}
	}
	return nil
}

// PaymentQRImage returns only the unaltered code of a confirmed, selected PDF.
// Partial or full recorded payment hides the original full-amount code.
func (s *Service) PaymentQRImage(id int64) (string, error) {
	if s.repo == nil {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if repo, ok := s.repo.(interface {
		PaymentCandidate(context.Context, int64) (domain.Document, string, string, error)
	}); ok {
		d, number, code, e := repo.PaymentCandidate(ctx, id)
		if e != nil {
			return "", errors.New("Архив недоступен")
		}
		if d.ID == 0 {
			return "", nil
		}
		return renderPaymentQR(d, number, code)
	}
	docs, e := s.repo.Documents(ctx)
	if e != nil {
		return "", errors.New("Архив недоступен")
	}
	var d domain.Document
	for _, x := range docs {
		if x.ID == id {
			d = x
			break
		}
	}
	if !d.Active || !d.Confirmed || d.AccountID == nil || d.Amount == nil || *d.Amount <= 0 || d.QR.Status != "found" || len(d.QR.Warnings) > 0 {
		return "", nil
	}
	for _, x := range docs {
		if x.ID != id && x.Active && x.AccountID != nil && *x.AccountID == *d.AccountID && x.Period == d.Period && !d.Preferred {
			return "", nil
		}
	}
	cat, e := s.repo.Catalog(ctx)
	if e != nil {
		return "", errors.New("Справочник недоступен")
	}
	var a domain.Account
	var code string
	for _, x := range cat.Accounts {
		if x.ID == *d.AccountID {
			a = x
			break
		}
	}
	for _, x := range cat.Providers {
		if x.ID == a.ProviderID && x.Active {
			code = x.Code
			break
		}
	}
	active := false
	for _, p := range cat.Properties {
		if p.ID == a.PropertyID && p.Active {
			active = true
			break
		}
	}
	if !a.Active || !active || code == "" {
		return "", nil
	}
	payments, e := s.repo.Payments(ctx)
	if e != nil {
		return "", errors.New("История недоступна")
	}
	for _, p := range payments {
		if p.AccountID == a.ID && p.Period == d.Period && p.VoidedAt == "" {
			return "", nil
		}
	}
	return renderPaymentQR(d, a.Number, code)
}
func renderPaymentQR(d domain.Document, number, code string) (string, error) {
	if d.Amount == nil || *d.Amount <= 0 || d.QR.Status != "found" || len(d.QR.Warnings) > 0 {
		return "", nil
	}
	var q domain.PaymentQR
	count := 0
	for _, x := range d.QR.Codes {
		if x.Format == "ST00012" {
			q = x
			count++
		}
	}
	if count != 1 || q.Raw == "" || len(q.Issues) > 0 || q.Provider != code || q.Account != number || q.Period != d.Period || q.Amount == nil || *q.Amount != *d.Amount || q.Fields["personalacc"] == "" || q.Fields["bic"] == "" || q.Fields["payeeinn"] == "" {
		return "", nil
	}
	// Never render a raw payload that contradicts its stored parsed fields.
	parsed := paymentqr.Parse(domain.QRInput{Page: q.Page, Text: q.Raw})
	if parsed.Format != q.Format || len(parsed.Issues) != 0 || parsed.Provider != q.Provider || parsed.Account != q.Account || parsed.Period != q.Period || parsed.Amount == nil || *parsed.Amount != *q.Amount || !maps.Equal(parsed.Fields, q.Fields) {
		return "", nil
	}
	result, e := paymentqr.Render(q.Raw)
	if e != nil {
		return "", errors.New("Не удалось восстановить исходный QR")
	}
	return result, nil
}

// DocumentExportName derives the suggested basename exclusively from the
// consistent catalogue snapshot, using the same sanitisation as autoimport.
func (s *Service) DocumentExportName(id int64) string {
	snap, err := s.GetBillingSnapshot()
	if err != nil {
		return "HomeBills.pdf"
	}
	for _, d := range snap.Documents {
		if d.ID != id {
			continue
		}
		var property, provider string
		if d.AccountID != nil {
			for _, a := range snap.Catalog.Accounts {
				if a.ID != *d.AccountID {
					continue
				}
				for _, p := range snap.Catalog.Properties {
					if p.ID == a.PropertyID {
						property = p.Name
						break
					}
				}
				for _, v := range snap.Catalog.Providers {
					if v.ID == a.ProviderID {
						provider = v.Name
						break
					}
				}
				break
			}
		}
		name := importer.WatchName(d.Period, property, provider, d.SHA256, d.Confirmed)
		if name != "" {
			return name + ".pdf"
		}
		break
	}
	return "HomeBills.pdf"
}
