package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows/registry"
)

const cfgKey = `Software\HomeBills`
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "HomeBills.Local"

type BackgroundSettings struct {
	Tray          bool   `json:"tray"`
	Autostart     bool   `json:"autostart"`
	Notifications bool   `json:"notifications"`
	Backup        bool   `json:"backup"`
	Status        string `json:"status"`
	TrayAvailable bool   `json:"trayAvailable"`
}
type backgroundState struct {
	mu     sync.Mutex
	quit   atomic.Bool
	tray   atomic.Bool
	cancel context.CancelFunc
	wg     sync.WaitGroup
	status string
}

func registryConfig() (registry.Key, error) {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, cfgKey, registry.QUERY_VALUE|registry.SET_VALUE)
	return k, e
}
func setting(k registry.Key, name string) bool { v, _, _ := k.GetIntegerValue(name); return v == 1 }
func setSetting(k registry.Key, name string, v bool) error {
	var n uint32
	if v {
		n = 1
	}
	return k.SetDWordValue(name, n)
}
func startupCommand() (string, error) {
	exe, e := os.Executable()
	if e != nil || !importer.LocalPath(exe) || strings.ContainsAny(exe, "\"\r\n") {
		return "", errors.New("Не удалось определить путь программы")
	}
	return "\"" + exe + "\"", nil
}
func autostartEnabled() bool {
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	_, _, e = k.GetStringValue(runName)
	return e == nil
}
func setAutostart(enabled bool) error {
	if !enabled && !autostartEnabled() {
		return nil
	}
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if !enabled {
		e = k.DeleteValue(runName)
		if e == registry.ErrNotExist {
			return nil
		}
		return e
	}
	cmd, e := startupCommand()
	if e != nil {
		return e
	}
	return k.SetStringValue(runName, cmd)
}
func (d *Desktop) GetBackgroundSettings() (BackgroundSettings, error) {
	d.background.mu.Lock()
	defer d.background.mu.Unlock()
	k, e := registryConfig()
	if e != nil {
		return BackgroundSettings{}, errors.New("Настройки Windows недоступны")
	}
	defer k.Close()
	status := d.background.status
	if status == "" {
		if last, _, e := k.GetStringValue("LastBackup"); e == nil {
			status = "Последняя автокопия: " + last
		}
	}
	return BackgroundSettings{Tray: setting(k, "Tray"), Autostart: autostartEnabled(), Notifications: setting(k, "Notifications"), Backup: setting(k, "Backup"), Status: status, TrayAvailable: trayReady.Load()}, nil
}
func (d *Desktop) SaveBackgroundSettings(p BackgroundSettings) (BackgroundSettings, error) {
	d.background.mu.Lock()
	k, e := registryConfig()
	if e == nil {
		e = setAutostart(p.Autostart)
		if e == nil {
			e = setSetting(k, "Tray", p.Tray)
		}
		if e == nil {
			e = setSetting(k, "Notifications", p.Notifications)
		}
		if e == nil {
			e = setSetting(k, "Backup", p.Backup)
		}
		d.background.tray.Store(setting(k, "Tray"))
		k.Close()
	}
	d.background.mu.Unlock()
	if e != nil {
		return BackgroundSettings{}, errors.New("Не удалось сохранить все настройки Windows; проверьте фактическое состояние")
	}
	return d.GetBackgroundSettings()
}
func (d *Desktop) startBackground(ctx context.Context) {
	p, _ := d.GetBackgroundSettings()
	d.background.tray.Store(p.Tray)
	go runTray(func() { wruntime.WindowShow(ctx); wruntime.WindowUnminimise(ctx) }, func() { d.background.quit.Store(true); wruntime.Quit(ctx) })
	work, cancel := context.WithCancel(context.Background())
	d.background.cancel = cancel
	d.background.wg.Add(1)
	go func() {
		defer d.background.wg.Done()
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-timer.C:
				wruntime.EventsEmit(ctx, "homebills:background-tick")
				d.backgroundTick(work)
			}
		}
	}()
}
func (d *Desktop) beforeClose(ctx context.Context) bool {
	d.saveWindow()
	if !d.background.quit.Load() && d.background.tray.Load() && trayReady.Load() {
		wruntime.WindowHide(ctx)
		return true
	}
	return false
}
func (d *Desktop) shutdown(ctx context.Context) {
	d.stopUpdate()
	if d.background.cancel != nil {
		d.background.cancel()
	}
	stopTray()
	d.background.wg.Wait()
}
func (d *Desktop) backgroundTick(work context.Context) {
	p, e := d.GetBackgroundSettings()
	if e != nil {
		return
	}
	if p.Notifications && trayReady.Load() {
		d.alertNew()
	}
	if p.Backup {
		d.dailyBackup(work)
	}
}
func (d *Desktop) alertNew() {
	state, e := d.svc.GetNotifications()
	if e != nil {
		return
	}
	d.background.mu.Lock()
	defer d.background.mu.Unlock()
	k, e := registryConfig()
	if e != nil {
		return
	}
	defer k.Close()
	if !setting(k, "Notifications") {
		return
	}
	raw, _, _ := k.GetStringValue("Alerted")
	old := map[string]bool{}
	_ = json.Unmarshal([]byte(raw), &old)
	next := map[string]bool{}
	fresh := false
	for _, n := range state.Items {
		if n.ReadAt != "" || n.ResolvedAt != "" {
			continue
		}
		h := sha256.Sum256([]byte(n.Key + "|" + n.CreatedAt))
		key := hex.EncodeToString(h[:])
		next[key] = true
		if !old[key] {
			fresh = true
		}
		if len(next) >= 1000 {
			break
		}
	}
	if fresh && !trayBalloon() {
		return
	}
	data, _ := json.Marshal(next)
	_ = k.SetStringValue("Alerted", string(data))
}
func (d *Desktop) dailyBackup(work context.Context) {
	d.background.mu.Lock()
	k, e := registryConfig()
	if e != nil {
		d.background.mu.Unlock()
		return
	}
	today := time.Now().Format("2006-01-02")
	last, _, _ := k.GetStringValue("LastBackup")
	enabled := setting(k, "Backup")
	k.Close()
	d.background.mu.Unlock()
	if !enabled || last == today {
		return
	}
	dir, e := storage.DefaultDir()
	if e == nil {
		e = importer.WatchDirectory(dir)
	}
	folder := filepath.Join(dir, "Backups")
	if e == nil {
		e = os.Mkdir(folder, 0700)
		if os.IsExist(e) {
			e = nil
		}
	}
	if e == nil {
		e = importer.WatchDirectory(folder)
	}
	// Don't delete user files. Stop at 30 automatic backups; manual backups elsewhere are unaffected.
	if e == nil {
		f, err := os.Open(folder)
		if err != nil {
			e = err
		} else {
			entries, err := f.ReadDir(1000)
			f.Close()
			if err != nil && !errors.Is(err, io.EOF) {
				e = err
			}
			count := 0
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), "auto-") && strings.HasSuffix(entry.Name(), storage.BackupExtension) {
					count++
				}
			}
			if count >= 30 || len(entries) >= 1000 {
				e = errors.New("Лимит резервных копий")
			}
		}
	}
	if e == nil {
		e = app.BackupContext(work, d.svc, filepath.Join(folder, "auto-"+time.Now().Format("20060102-150405.000000000")+storage.BackupExtension))
	}
	d.background.mu.Lock()
	defer d.background.mu.Unlock()
	if e != nil {
		d.background.status = "Автокопия не создана. Проверьте папку Backups, лимит 30 копий и свободное место."
		return
	}
	k, e = registryConfig()
	if e == nil {
		_ = k.SetStringValue("LastBackup", today)
		k.Close()
	}
	d.background.status = fmt.Sprintf("Последняя автокопия: %s", today)
}
