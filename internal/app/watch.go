package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
)

func (s *Service) GetWatchSettings() (domain.WatchSettings, error) {
	if s.repo == nil {
		return domain.WatchSettings{}, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.repo.WatchSettings(ctx)
}
func (s *Service) SaveWatchSettings(p domain.WatchSettings) (domain.WatchSettings, error) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.repo == nil {
		return p, errors.New("Локальная база недоступна")
	}
	if !p.ValidInterval() {
		return p, errors.New("Выберите интервал 30, 60, 300 или 900 секунд")
	}
	if p.Folder != "" {
		p.Folder = filepath.Clean(p.Folder)
	}
	if p.Enabled && importer.WatchDirectory(p.Folder) != nil {
		return p, errors.New("Выберите доступную локальную папку без ссылок")
	}
	if p.Folder != "" && !importer.LocalPath(p.Folder) {
		return p, errors.New("Выберите локальную папку")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SaveWatchSettings(ctx, p); err != nil {
		return p, errors.New("Не удалось сохранить настройки папки")
	}
	s.watcher = importer.Watcher{}
	return p, nil
}
func (s *Service) ScanWatchFolder() (domain.WatchScan, error) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	out := domain.WatchScan{Report: domain.ImportReport{Items: []domain.ImportItem{}}, Pending: []int64{}}
	p, e := s.GetWatchSettings()
	if e != nil {
		return out, e
	}
	if !p.Enabled {
		out.Message = "Автоимпорт выключен"
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	result, e := s.watcher.Scan(ctx, p.Folder, time.Now(), func(name string, data []byte) (int64, bool, error) {
		return s.repo.ImportWatchedDocument(ctx, name, data)
	})
	out.Report = result.Report
	out.Waiting = result.Waiting
	if e != nil {
		out.Message = "Папка недоступна или превышен лимит; проверим позже"
	} else {
		out.Message = "Папка проверена"
	}
	// Process already imported pending documents even if the source folder disconnects.
	ids, err := s.repo.PendingWatched(ctx)
	if err != nil {
		return out, errors.New("Не удалось прочитать очередь распознавания")
	}
	out.Pending = ids
	if e == nil {
		note, more := s.renameWatched(ctx, p.Folder)
		out.Message += note
		if more {
			out.Waiting++
		}
	}
	return out, nil
}

// FinishWatchNames runs after recognition, using only observations from the
// current enabled folder; it cannot rename arbitrary caller-supplied paths.
func (s *Service) FinishWatchNames() (string, error) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	p, e := s.GetWatchSettings()
	if e != nil {
		return "", e
	}
	if !p.Enabled {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	note, _ := s.renameWatched(ctx, p.Folder)
	return note, nil
}
func (s *Service) renameWatched(ctx context.Context, folder string) (string, bool) {
	names, e := s.repo.WatchedNames(ctx)
	if e != nil {
		return " · не удалось получить имена PDF", false
	}
	r := s.watcher.RenameProcessed(ctx, folder, names)
	note := ""
	if r.Renamed > 0 {
		note += fmt.Sprintf(" · переименовано: %d", r.Renamed)
	}
	if r.Failed > 0 {
		note += fmt.Sprintf(" · не переименовано: %d (повторим позже)", r.Failed)
	}
	return note, r.More
}
