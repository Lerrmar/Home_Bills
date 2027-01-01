package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

const QuietPeriod = 3 * time.Second
const MaxWatchEntries = 10000
const MaxWatchBatch = 8

var ErrChanging = errors.New("Файл ещё записывается или занят")

// WatchDirectory disallows network paths and links/reparse points in the chosen
// directory and every ancestor. Watch only the explicitly selected folder.
func WatchDirectory(path string) error {
	if !LocalPath(path) || !localDrive(path) || filepath.Clean(path) != path {
		return ErrRead
	}
	for p := path; ; p = filepath.Dir(p) {
		i, e := os.Lstat(p)
		if e != nil || !i.IsDir() || i.Mode()&os.ModeSymlink != 0 || !plainPath(p) {
			return ErrRead
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return nil
}
func sameFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Keep the read handle open until the bytes, metadata and structural preflight
// have all been verified. On Windows this handle denies concurrent write/delete.
func readStable(ctx context.Context, path string, expected os.FileInfo) ([]byte, error) {
	return readStableValidated(ctx, path, expected, CheckPDF)
}

// The same handle and ancestor checks apply to invoices and receipts.
func readStableValidated(ctx context.Context, path string, expected os.FileInfo, validate func([]byte) error) ([]byte, error) {
	if WatchDirectory(filepath.Dir(path)) != nil || !plainPath(path) {
		return nil, ErrRead
	}
	f, e := openStable(path)
	if e != nil {
		return nil, ErrChanging
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil || !before.Mode().IsRegular() || !sameFile(before, expected) {
		return nil, ErrChanging
	}
	if before.Size() > domain.MaxPDFBytes {
		return nil, ErrTooLarge
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	data, e := io.ReadAll(io.LimitReader(f, domain.MaxPDFBytes+1))
	if e != nil {
		return nil, ErrChanging
	}
	after, e := f.Stat()
	if e != nil || !sameFile(before, after) || int64(len(data)) != before.Size() {
		return nil, ErrChanging
	}
	current, e := os.Lstat(path)
	if e != nil || !sameFile(before, current) || !plainPath(path) || WatchDirectory(filepath.Dir(path)) != nil {
		return nil, ErrChanging
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e = validate(data); e != nil {
		return nil, e
	}
	return data, nil
}

type observation struct {
	info          os.FileInfo
	since         time.Time
	done          bool
	digest        string
	renameAttempt time.Time
}
type Watcher struct {
	folder  string
	entries map[string]observation
}
type WatchResult struct {
	Report  domain.ImportReport
	Waiting int
	Limited bool
}

// Scan is intentionally synchronous and called by a serialized application timer.
// Identical metadata is cached only in memory; durable SHA256 dedup is in SQLite.
func (w *Watcher) Scan(ctx context.Context, folder string, now time.Time, save func(string, []byte) (int64, bool, error)) (WatchResult, error) {
	result := WatchResult{Report: domain.ImportReport{Items: []domain.ImportItem{}}}
	if e := WatchDirectory(folder); e != nil {
		return result, e
	}
	if w.folder != folder || w.entries == nil {
		w.folder = folder
		w.entries = map[string]observation{}
	}
	f, e := os.Open(folder)
	if e != nil {
		return result, ErrRead
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil {
		return result, ErrRead
	}
	current, e := os.Lstat(folder)
	if e != nil || !os.SameFile(opened, current) || WatchDirectory(folder) != nil {
		return result, ErrRead
	}
	paths, e := f.ReadDir(MaxWatchEntries + 1)
	if e != nil && e != io.EOF {
		return result, ErrRead
	}
	if len(paths) > MaxWatchEntries {
		result.Limited = true
		return result, errors.New("Слишком много элементов в папке (более 10 000). Выберите отдельную папку квитанций")
	}
	seen := map[string]bool{}
	processed := 0
	for _, entry := range paths {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if !IsPDF(entry.Name()) || entry.IsDir() {
			continue
		}
		path := filepath.Join(folder, entry.Name())
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || !plainPath(path) {
			continue
		}
		seen[path] = true
		old := w.entries[path]
		if !sameFile(old.info, info) {
			old = observation{info: info, since: now}
			w.entries[path] = old
		}
		if old.done {
			continue
		}
		if now.Sub(old.since) < QuietPeriod || processed >= MaxWatchBatch {
			result.Waiting++
			continue
		}
		processed++
		current, e := os.Lstat(folder)
		if e != nil || !os.SameFile(opened, current) || WatchDirectory(folder) != nil {
			return result, ErrRead
		}
		data, e := readStable(ctx, path, info)
		if errors.Is(e, ErrChanging) {
			result.Waiting++
			continue
		}
		// A PDF with no valid EOF can still be an interrupted or unfinished download.
		// Wait for a further observation before reporting a stable invalid file.
		if errors.Is(e, ErrInvalidPDF) && now.Sub(old.since) < 2*QuietPeriod {
			result.Waiting++
			continue
		}
		item := domain.ImportItem{Name: DisplayName(path), Status: "error"}
		if e != nil {
			item.Message = e.Error()
			old.done = true
		} else {
			id, duplicate, err := save(item.Name, data)
			if err != nil {
				item.Message = "Не удалось сохранить PDF; повторим при следующей проверке"
			} else {
				old.done = true
				if id > 0 {
					h := sha256.Sum256(data)
					old.digest = hex.EncodeToString(h[:])
				}
				item.DocumentID = id
				if duplicate {
					item.Status = "duplicate"
					item.Message = "Уже обработан или ранее удалён"
				} else {
					item.Status = "added"
					item.Message = "Добавлен, ожидает распознавания"
				}
			}
		}
		w.entries[path] = old
		result.Report.Add(item)
	}
	for path := range w.entries {
		if !seen[path] {
			delete(w.entries, path)
		}
	}
	return result, nil
}
