package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"github.com/Lerrmar/Home_Bills/internal/update"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

type UpdateProgress struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
	Path    string `json:"path"`
	Backup  string `json:"backup"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Speed   int64  `json:"speed"`
	Running bool   `json:"running"`
	Ready   bool   `json:"ready"`
}

func (d *Desktop) CheckUpdate() (update.Offer, error) {
	d.releaseMu.Lock()
	if d.updateProgress.Running || d.updateClosing {
		d.releaseMu.Unlock()
		return update.Offer{Message: "Дождитесь завершения операции"}, nil
	}
	d.offer = update.Offer{}
	d.updateProgress = UpdateProgress{}
	d.releaseMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	o, e := update.Check(ctx, update.Client(), domain.Version)
	if e != nil {
		return update.Offer{Message: e.Error()}, nil
	}
	d.releaseMu.Lock()
	if !d.updateProgress.Running {
		d.offer = o
	}
	d.releaseMu.Unlock()
	return o, nil
}
func (d *Desktop) UpdateFolder(initial string) string {
	if importer.WatchDirectory(initial) == nil {
		return initial
	}
	if p, e := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); e == nil && importer.WatchDirectory(p) == nil {
		return p
	}
	if p, e := os.UserHomeDir(); e == nil && importer.WatchDirectory(p) == nil {
		return p
	}
	return ""
}
func (d *Desktop) ChooseUpdateFolder(initial string) (string, error) {
	if d.ctx == nil {
		return "", errors.New("Окно приложения недоступно")
	}
	p, e := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{Title: "Папка для установщика Home Bills", DefaultDirectory: d.UpdateFolder(initial)})
	if e != nil {
		return "", errors.New("Не удалось открыть выбор папки")
	}
	if p != "" && importer.WatchDirectory(p) != nil {
		return "", errors.New("Выберите доступную локальную папку без ссылок")
	}
	return p, nil
}
func (d *Desktop) GetUpdateProgress() UpdateProgress {
	d.releaseMu.Lock()
	defer d.releaseMu.Unlock()
	return d.updateProgress
}
func (d *Desktop) CancelUpdate() {
	d.releaseMu.Lock()
	defer d.releaseMu.Unlock()
	if d.updateCancel != nil {
		d.updateCancel()
	}
}
func (d *Desktop) stopUpdate() {
	d.releaseMu.Lock()
	d.updateClosing = true
	if d.updateCancel != nil {
		d.updateCancel()
	}
	done := d.updateDone
	d.releaseMu.Unlock()
	if done != nil {
		<-done
	}
}
func updateDiskError(e error) error {
	switch {
	case errors.Is(e, windows.ERROR_ALREADY_EXISTS) || errors.Is(e, windows.ERROR_FILE_EXISTS) || errors.Is(e, os.ErrExist):
		return errors.New("Файл с таким именем уже существует. Выберите другую папку; перезапись запрещена.")
	case errors.Is(e, windows.ERROR_ACCESS_DENIED):
		return errors.New("Windows отказала в доступе. Выберите другую локальную папку и проверьте разрешения.")
	case errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, windows.ERROR_LOCK_VIOLATION):
		return errors.New("Windows заблокировала файл (он может проверяться антивирусом или быть открыт). Повторите попытку.")
	case errors.Is(e, windows.ERROR_DISK_FULL) || errors.Is(e, windows.ERROR_HANDLE_DISK_FULL):
		return errors.New("Недостаточно места на диске.")
	default:
		return errors.New("Не удалось сохранить установщик на диске. Проверьте папку, свободное место и права доступа.")
	}
}

// saveUpdate publishes a verified temporary file without replacing an existing target.
func saveUpdate(ctx context.Context, temp, path string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if filepath.Dir(temp) != filepath.Dir(path) || importer.WatchDirectory(filepath.Dir(path)) != nil {
		return errors.New("Папка сохранения недоступна")
	}
	from, e := windows.UTF16PtrFromString(temp)
	if e != nil {
		return updateDiskError(e)
	}
	to, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return updateDiskError(e)
	}
	if e = windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH); e != nil {
		return updateDiskError(e)
	}
	return nil
}
func (d *Desktop) DownloadUpdate(folder string) (saved string, err error) {
	d.releaseMu.Lock()
	if d.updateProgress.Running || d.updateClosing || !d.offer.Downloadable {
		d.releaseMu.Unlock()
		return "", errors.New("Сначала проверьте наличие обновления и завершите текущую операцию")
	}
	o := d.offer
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	d.updateCancel = cancel
	d.updateDone = done
	d.updateProgress = UpdateProgress{Running: true, Stage: "prepare", Message: "Подготовка локальной папки"}
	d.releaseMu.Unlock()
	defer func() {
		cancel()
		d.releaseMu.Lock()
		defer d.releaseMu.Unlock()
		d.updateProgress.Running = false
		d.updateProgress.Speed = 0
		if err != nil {
			d.updateProgress.Stage = "error"
			if errors.Is(err, context.Canceled) {
				d.updateProgress.Stage = "cancelled"
				err = errors.New("Операция отменена. Неполный установщик удалён.")
			}
			d.updateProgress.Message = err.Error()
		} else {
			d.updateProgress.Stage = "ready"
			d.updateProgress.Ready = true
			d.updateProgress.Message = "Установщик сохранён. SHA-256 совпадает. Можно открыть папку или запустить установку."
		}
		d.updateCancel = nil
		close(done)
	}()
	set := func(stage, msg string, n, total, speed int64) {
		d.releaseMu.Lock()
		defer d.releaseMu.Unlock()
		p := &d.updateProgress
		p.Stage = stage
		p.Message = msg
		p.Done = n
		p.Total = total
		p.Speed = speed
	}
	if importer.WatchDirectory(folder) != nil {
		return "", errors.New("Выберите доступную локальную папку без ссылок")
	}
	path := filepath.Join(folder, o.Filename())
	d.releaseMu.Lock()
	d.updateProgress.Path = path
	d.releaseMu.Unlock()
	if _, e := os.Lstat(path); !os.IsNotExist(e) {
		if e == nil {
			e = os.ErrExist
		}
		return "", updateDiskError(e)
	}
	dir, e := storage.DefaultDir()
	if e != nil {
		return "", errors.New("Не удалось открыть папку локальной базы")
	}
	safety := filepath.Join(dir, "before-update-"+time.Now().UTC().Format("20060102-150405.000000000")+storage.BackupExtension)
	if e = app.BackupContextProgress(ctx, d.svc, safety, func(stage string, n, total int64) {
		msg := map[string]string{"backup-wait": "Ожидаем завершения импорта", "backup-snapshot": "Создаём согласованный снимок базы (точный размер пока неизвестен)", "backup-copy": "Сохраняем страховочную копию"}[stage]
		set(stage, msg, n, total, 0)
	}); e != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(e, context.DeadlineExceeded) {
			return "", errors.New("Истекло время резервирования (15 минут). Загрузка не начата.")
		}
		return "", errors.New("Не удалось создать страховочную копию. Проверьте свободное место; загрузка не начата.")
	}
	d.releaseMu.Lock()
	d.updateProgress.Backup = safety
	d.releaseMu.Unlock()
	if e = ctx.Err(); e != nil {
		return "", e
	}
	set("download", "Скачиваем установщик с GitHub", 0, o.Size, 0)
	f, e := os.CreateTemp(folder, ".homebills-update-*.part")
	if e != nil {
		return "", updateDiskError(e)
	}
	temp := f.Name()
	defer os.Remove(temp)
	start := time.Now()
	downloadCtx, stop := context.WithTimeout(ctx, 15*time.Minute)
	e = update.DownloadProgress(downloadCtx, update.Client(), o, f, func(n int64) {
		speed := int64(float64(n) / max(time.Since(start).Seconds(), 0.001))
		set("download", "Скачиваем установщик с GitHub", n, o.Size, speed)
	})
	stop()
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	if e == nil {
		set("verify", "Размер и SHA-256 совпали. Записываем файл на диск", o.Size, o.Size, 0)
		if x := f.Sync(); x != nil {
			e = updateDiskError(x)
		}
	}
	if ce := f.Close(); e == nil && ce != nil {
		e = updateDiskError(ce)
	}
	if e != nil {
		return "", e
	}
	if e = saveUpdate(ctx, temp, path); e != nil {
		return "", e
	}
	return path, nil
}
func (d *Desktop) OpenUpdateFolder() error {
	p := d.GetUpdateProgress()
	if p.Path == "" || importer.WatchDirectory(filepath.Dir(p.Path)) != nil {
		return errors.New("Папка сохранения недоступна")
	}
	return openUpdatePath(filepath.Dir(p.Path))
}
func openUpdatePath(path string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return errors.New("Путь недоступен")
	}
	if e = windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL); e != nil {
		return errors.New("Windows не удалось открыть выбранный путь")
	}
	return nil
}
func (d *Desktop) InstallUpdate() error {
	d.releaseMu.Lock()
	defer d.releaseMu.Unlock()
	p := d.updateProgress
	if !p.Ready || p.Running || d.updateClosing || filepath.Base(p.Path) != d.offer.Filename() {
		return errors.New("Сначала скачайте проверенный установщик")
	}
	if importer.ValidateLocalFile(p.Path) != nil {
		return errors.New("Установщик недоступен")
	}
	path, e := windows.UTF16PtrFromString(p.Path)
	if e != nil {
		return errors.New("Путь недоступен")
	}
	h, e := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return updateDiskError(e)
	}
	f := os.NewFile(uintptr(h), p.Path)
	defer f.Close()
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return errors.New("Установщик недоступен")
	}
	if e = update.Verify(d.offer, f); e != nil {
		return e
	}
	if d.ctx == nil {
		return errors.New("Окно приложения недоступно")
	}
	answer, e := runtime.MessageDialog(d.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "Home Bills — установка", Message: "Запустить проверенный установщик? Если он попросит завершить Home Bills, закройте программу, включая трей.", Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
	if e != nil {
		return errors.New("Не удалось открыть подтверждение установки")
	}
	if answer != "Yes" {
		return errors.New("Запуск установки отменён")
	}
	if e = openUpdatePath(p.Path); e != nil {
		return fmt.Errorf("Не удалось запустить установщик. Откройте папку и запустите файл вручную.")
	}
	return nil
}
