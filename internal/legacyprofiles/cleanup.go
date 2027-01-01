// Package legacyprofiles only removes retired Home Bills browser profiles.
// There is no browser launch, session reading or site communication.
package legacyprofiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var codes = []string{"residentid", "epd47", "rtk", "rks"}

const Confirmation = "УДАЛИТЬ ПРОФИЛИ"

// cleanup uses a fixed, OS-derived root. Unknown siblings are intentionally left alone.
func cleanup(root, confirmation string, check func(string) error, lock func(string) (func(), error), running func() (bool, error)) (int, error) {
	if confirmation != Confirmation {
		return 0, errors.New("Введите УДАЛИТЬ ПРОФИЛИ для подтверждения")
	}
	if !filepath.IsAbs(root) || filepath.Base(root) != "HomeBills.BrowserProfiles" {
		return 0, errors.New("Недопустимый путь профилей")
	}
	if err := check(root); os.IsNotExist(err) {
		return 0, nil
	} else if err != nil {
		return 0, errors.New("Небезопасный путь профилей")
	}
	// Check all directory ancestors and reject junctions.
	for p := filepath.Dir(root); ; p = filepath.Dir(p) {
		if err := check(p); err != nil {
			return 0, errors.New("Небезопасный путь профилей")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return 0, errors.New("Папка профилей недоступна")
	}
	unlock, err := lock(root)
	if err != nil {
		return 0, errors.New("Старые профили заняты")
	}
	defer unlock()
	if active, e := running(); e != nil || active {
		return 0, errors.New("Закройте все окна и фоновые процессы Edge обычным способом, затем повторите")
	}
	// Validate all targets before removing any. Never follow reparse points.
	targets := []string{}
	for _, code := range codes {
		path := filepath.Join(root, code)
		if e := check(path); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return 0, errors.New("Небезопасный путь профиля")
		}
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() {
			return 0, errors.New("Недопустимая папка профиля")
		}
		if e = filepath.WalkDir(path, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			return check(p)
		}); e != nil {
			return 0, errors.New("Обнаружены перенаправленные или недоступные файлы; очистка отменена")
		}
		targets = append(targets, path)
	}
	count := 0
	for _, path := range targets {
		if active, e := running(); e != nil || active {
			return count, errors.New("Edge запущен; очистка остановлена")
		}
		if e := filepath.WalkDir(path, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			return check(p)
		}); e != nil {
			return count, errors.New("Путь изменился; очистка остановлена")
		}
		if e := os.RemoveAll(path); e != nil {
			return count, errors.New("Не удалось полностью удалить старый профиль; повторите позже")
		}
		count++
	}
	return count, nil
}
