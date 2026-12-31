package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type Desktop struct {
	ctx context.Context
	svc *app.Service
}

func (d *Desktop) startup(ctx context.Context) { d.ctx = ctx }

var pdfFilters = []runtime.FileFilter{{DisplayName: "PDF-квитанции (*.pdf)", Pattern: "*.pdf"}}

func (d *Desktop) ChoosePDFs() (domain.ImportReport, error) {
	if d.ctx == nil {
		return domain.ImportReport{}, errors.New("Окно приложения недоступно")
	}
	paths, err := runtime.OpenMultipleFilesDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите PDF-квитанции", Filters: pdfFilters})
	if err != nil {
		return domain.ImportReport{}, errors.New("Не удалось открыть диалог выбора файлов")
	}
	return d.svc.ImportPaths(paths)
}
func (d *Desktop) ChooseFolder() (domain.ImportReport, error) {
	if d.ctx == nil {
		return domain.ImportReport{}, errors.New("Окно приложения недоступно")
	}
	path, err := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите папку с квитанциями"})
	if err != nil {
		return domain.ImportReport{}, errors.New("Не удалось открыть диалог выбора папки")
	}
	if path == "" {
		return domain.ImportReport{Items: []domain.ImportItem{}}, nil
	}
	return d.svc.ImportFolder(path)
}
func (d *Desktop) ExportPDF(id int64) (bool, error) {
	if d.ctx == nil {
		return false, errors.New("Окно приложения недоступно")
	}
	raw, err := d.svc.PreviewDocument(id)
	if err != nil {
		return false, err
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return false, errors.New("Не удалось прочитать оригинал")
	}
	path, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить оригинал PDF", DefaultFilename: "HomeBills.pdf", Filters: pdfFilters})
	if err != nil {
		return false, errors.New("Не удалось открыть диалог сохранения")
	}
	if path == "" {
		return false, nil
	}
	if filepath.Ext(path) == "" {
		path += ".pdf"
	}
	if !importer.LocalPath(path) || !importer.IsPDF(path) {
		return false, errors.New("Выберите локальный файл с расширением PDF")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, errors.New("Не удалось создать файл. Выберите новое имя, существующие файлы не перезаписываются")
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		return false, errors.New("Не удалось сохранить оригинал")
	}
	return true, nil
}
