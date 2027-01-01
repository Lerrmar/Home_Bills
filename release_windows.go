package main

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"github.com/Lerrmar/Home_Bills/internal/update"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (d *Desktop) CheckUpdate() (update.Offer, error) {
	d.releaseMu.Lock()
	defer d.releaseMu.Unlock()
	d.offer = update.Offer{}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	o, e := update.Check(ctx, update.Client(), domain.Version)
	if e != nil {
		// Check returns only sanitized, user-facing messages. Preserve them across Wails.
		return update.Offer{Message: e.Error()}, nil
	}
	d.offer = o
	return o, nil
}

func (d *Desktop) DownloadUpdate() (string, error) {
	d.releaseMu.Lock()
	defer d.releaseMu.Unlock()
	if d.ctx == nil || !d.offer.Downloadable {
		return "", errors.New("Сначала проверьте наличие обновления")
	}
	path, e := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{Title: "Сохранить проверенный установщик", DefaultFilename: d.offer.Filename(), Filters: []runtime.FileFilter{{DisplayName: "Установщик EXE", Pattern: "*.exe"}}})
	if e != nil || path == "" {
		return "", e
	}
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", errors.New("Выберите новый файл EXE")
	}
	// Never download over an existing file or into a non-local directory.
	if !importer.LocalPath(path) || importer.WatchDirectory(filepath.Dir(path)) != nil {
		return "", errors.New("Выберите локальный файл")
	}
	if _, e = os.Lstat(path); !os.IsNotExist(e) {
		return "", errors.New("Выберите новое имя; существующие файлы не перезаписываются")
	}
	dir, e := storage.DefaultDir()
	if e != nil {
		return "", e
	}
	safety := filepath.Join(dir, "before-update-"+time.Now().UTC().Format("20060102-150405.000000000")+".homebills")
	if e = app.BackupContext(context.Background(), d.svc, safety); e != nil {
		return "", errors.New("Не удалось создать страховочную копию. Загрузка отменена")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	f, e := os.CreateTemp(filepath.Dir(path), ".homebills-update-*.part")
	if e != nil {
		return "", e
	}
	temp := f.Name()
	defer os.Remove(temp)
	e = update.Download(ctx, update.Client(), d.offer, f)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return "", e
	}
	from, e := windows.UTF16PtrFromString(temp)
	if e != nil {
		return "", e
	}
	to, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return "", e
	}
	if e = windows.MoveFileEx(from, to, 0); e != nil {
		return "", errors.New("Не удалось сохранить установщик без перезаписи")
	}
	return path, nil
}
