package main

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/update"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

type Desktop struct {
	transferMu                   sync.Mutex
	transferPath, transferDigest string
	ctx                          context.Context
	svc                          *app.Service
	background                   backgroundState
	releaseMu                    sync.Mutex
	offer                        update.Offer
	updateProgress               UpdateProgress
	updateCancel                 context.CancelFunc
	updateDone                   chan struct{}
	updateClosing                bool
}

func (d *Desktop) startup(ctx context.Context) { d.ctx = ctx; d.startBackground(ctx) }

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
	path, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить оригинал PDF", DefaultFilename: d.svc.DocumentExportName(id), Filters: pdfFilters})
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

var receiptFilters = []runtime.FileFilter{{DisplayName: "Банковские чеки (*.pdf;*.png;*.jpg;*.jpeg)", Pattern: "*.pdf;*.png;*.jpg;*.jpeg"}}

func (d *Desktop) ChooseReceipt(id int64) (bool, error) {
	if d.ctx == nil {
		return false, errors.New("Окно приложения недоступно")
	}
	path, err := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите банковский чек", Filters: receiptFilters})
	if err != nil {
		return false, errors.New("Не удалось открыть диалог выбора чека")
	}
	if path == "" {
		return false, nil
	}
	if err = d.svc.AttachReceiptPath(id, path); err != nil {
		return false, err
	}
	return true, nil
}
func (d *Desktop) ExportReceipt(id int64) (bool, error) {
	if d.ctx == nil {
		return false, errors.New("Окно приложения недоступно")
	}
	r, err := d.svc.ReadReceipt(id)
	if err != nil {
		return false, err
	}
	ext := map[string]string{"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg"}[r.MIME]
	if ext == "" {
		return false, errors.New("Неизвестный формат чека")
	}
	path, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить оригинал чека", DefaultFilename: "HomeBills-receipt" + ext, Filters: receiptFilters})
	if err != nil {
		return false, errors.New("Не удалось открыть диалог сохранения")
	}
	if path == "" {
		return false, nil
	}
	if filepath.Ext(path) == "" {
		path += ext
	}
	actual := strings.ToLower(filepath.Ext(path))
	if !importer.LocalPath(path) || (actual != ext && !(ext == ".jpg" && actual == ".jpeg")) {
		return false, errors.New("Выберите локальный файл с расширением " + ext)
	}
	data, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return false, errors.New("Не удалось прочитать оригинал чека")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, errors.New("Выберите новое имя: существующие файлы не перезаписываются")
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		return false, errors.New("Не удалось сохранить чек")
	}
	return true, nil
}

// ChooseWatchFolder changes only the local folder setting; cancel leaves it unchanged.
func (d *Desktop) ChooseWatchFolder() (domain.WatchSettings, error) {
	if d.ctx == nil {
		return domain.WatchSettings{}, errors.New("Окно приложения недоступно")
	}
	current, err := d.svc.GetWatchSettings()
	if err != nil {
		return current, err
	}
	path, err := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите папку для автоматического импорта"})
	if err != nil {
		return current, errors.New("Не удалось открыть диалог выбора папки")
	}
	if path == "" {
		return current, nil
	}
	return d.svc.SaveWatchSettings(domain.WatchSettings{Folder: path, Enabled: true, IntervalSeconds: current.IntervalSeconds})
}

// OpenWatchFolder opens only the directory previously selected in settings.
func (d *Desktop) OpenWatchFolder() error {
	p, e := d.svc.GetWatchSettings()
	if e != nil || importer.WatchDirectory(p.Folder) != nil {
		return errors.New("Выбранная локальная папка недоступна. Проверьте настройки автоимпорта")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	folder, e := windows.UTF16PtrFromString(p.Folder)
	if e != nil {
		return errors.New("Некорректный путь папки")
	}
	if e = windows.ShellExecute(0, verb, folder, nil, nil, windows.SW_SHOWNORMAL); e != nil {
		return errors.New("Не удалось открыть папку в Проводнике")
	}
	return nil
}

// developerSupportURL is the sole application destination for voluntary support.
const developerSupportURL = "https://boosty.to/armorandrum"

// OpenDeveloperSupport delegates the fixed HTTPS URL to the default Windows browser.
// It does not read local data or make a network request from Home Bills.
func (d *Desktop) OpenDeveloperSupport() error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(developerSupportURL)
	if err := windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return errors.New("Не удалось открыть страницу Boosty во внешнем браузере")
	}
	return nil
}
