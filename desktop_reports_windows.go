package main

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (d *Desktop) ExportAnalytics(f analytics.Filter) (bool, error) {
	if d.ctx == nil {
		return false, errors.New("Окно приложения недоступно")
	}
	report, e := d.svc.GetAnalytics(f)
	if e != nil {
		return false, e
	}
	path, e := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить отчёт Excel", DefaultFilename: "HomeBills-" + f.From + "-" + f.To + ".xlsx", Filters: []runtime.FileFilter{{DisplayName: "Excel (*.xlsx)", Pattern: "*.xlsx"}}})
	if e != nil || path == "" {
		return false, e
	}
	if filepath.Ext(path) == "" {
		path += ".xlsx"
	}
	if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
		return false, errors.New("Выберите файл .xlsx")
	}
	if e = importer.WriteNewFile(path, func(w io.Writer) error { return analytics.WriteXLSX(w, report) }); e != nil {
		return false, errors.New("Не удалось создать отчёт. Выберите новое локальное имя")
	}
	return true, nil
}

var backupFilters = []runtime.FileFilter{{DisplayName: "Резервная копия Home Bills (*.homebills)", Pattern: "*.homebills"}}

func (d *Desktop) SaveBackup() (bool, error) {
	if d.ctx == nil {
		return false, errors.New("Окно приложения недоступно")
	}
	path, e := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить резервную копию", DefaultFilename: "HomeBills-" + time.Now().Format("20060102-150405") + ".homebills", Filters: backupFilters})
	if e != nil || path == "" {
		return false, e
	}
	if filepath.Ext(path) == "" {
		path += ".homebills"
	}
	if e = d.svc.Backup(path); e != nil {
		return false, e
	}
	return true, nil
}
func (d *Desktop) RestoreBackup(confirmation string) (string, error) {
	if d.ctx == nil || confirmation != "ВОССТАНОВИТЬ" {
		return "", errors.New("Восстановление требует подтверждения")
	}
	path, e := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите резервную копию", Filters: backupFilters})
	if e != nil || path == "" {
		return "", e
	}
	return d.svc.Restore(path, confirmation)
}

// PreviewTransfer selects a copy and validates it without touching the live DB.
// The final restore revalidates the bytes and requires the same SHA-256.
func (d *Desktop) PreviewTransfer() (*storage.BackupPreview, error) {
	d.transferMu.Lock()
	defer d.transferMu.Unlock()
	d.transferPath = ""
	d.transferDigest = ""
	if d.ctx == nil {
		return nil, errors.New("Окно приложения недоступно")
	}
	path, e := runtime.OpenFileDialog(d.ctx, runtime.OpenDialogOptions{Title: "Выберите копию для переноса", Filters: backupFilters})
	if e != nil || path == "" {
		return nil, e
	}
	preview, e := app.InspectTransfer(d.svc, path)
	if e != nil {
		return nil, e
	}
	d.transferPath = path
	d.transferDigest = preview.Digest
	return &preview, nil
}
func (d *Desktop) RestoreTransfer(confirmation string) (string, error) {
	d.transferMu.Lock()
	defer d.transferMu.Unlock()
	path, digest := d.transferPath, d.transferDigest
	d.transferPath = ""
	d.transferDigest = ""
	return app.RestoreTransfer(d.svc, path, digest, confirmation)
}
