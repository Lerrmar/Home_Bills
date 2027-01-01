package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

var months = [...]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}

// WatchName uses only confirmed catalogue fields. Unverified documents get a
// distinct review name so the original download name is free for next month.
func WatchName(period, property, provider, digest string, confirmed bool) string {
	if confirmed {
		t, err := time.Parse("2006-01", period)
		if err == nil && t.Year() > 0 && t.Format("2006-01") == period && strings.TrimSpace(property) != "" && strings.TrimSpace(provider) != "" {
			return fmt.Sprintf("%s %04d — %s — %s", months[t.Month()-1], t.Year(), safeNamePart(property), safeNamePart(provider))
		}
	}
	if b, e := hex.DecodeString(digest); e == nil && len(b) == sha256.Size {
		return "На проверку — " + digest[:12]
	}
	return ""
}
func safeNamePart(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Trim(strings.Join(strings.Fields(s), " "), ". ")
	r := []rune(s)
	if len(r) > 44 {
		s = string(r[:44])
	}
	s = strings.Trim(s, ". ")
	if s == "" {
		return "Без названия"
	}
	return s
}
func matchesWatchName(name, base string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".pdf")
	base = strings.ToLower(base)
	if name == base {
		return true
	}
	if !strings.HasPrefix(name, base+" (") || !strings.HasSuffix(name, ")") {
		return false
	}
	n, e := strconv.Atoi(name[len(base)+2 : len(name)-1])
	return e == nil && n >= 2 && n <= 1000
}

type RenameResult struct {
	Renamed, Failed int
	More            bool
}

// RenameProcessed only touches observed, successfully committed PDFs in the
// currently selected directory. Re-read the exact bytes under a stable handle.
func (w *Watcher) RenameProcessed(ctx context.Context, folder string, names map[string]string) RenameResult {
	var result RenameResult
	if w.folder != folder || WatchDirectory(folder) != nil {
		return result
	}
	paths := make([]string, 0, len(w.entries))
	for path, entry := range w.entries {
		if entry.done && entry.digest != "" && names[entry.digest] != "" && !matchesWatchName(filepath.Base(path), names[entry.digest]) {
			paths = append(paths, path)
		}
	}
	sort.Slice(paths, func(i, j int) bool {
		a, b := w.entries[paths[i]].renameAttempt, w.entries[paths[j]].renameAttempt
		if a.Equal(b) {
			return paths[i] < paths[j]
		}
		return a.Before(b)
	})
	for i, path := range paths {
		if i >= MaxWatchBatch || ctx.Err() != nil {
			result.More = true
			break
		}
		old := w.entries[path]
		dest, e := renamePDF(ctx, path, old.info, old.digest, names[old.digest])
		if e != nil {
			result.Failed++
			old.renameAttempt = time.Now()
			w.entries[path] = old
			continue
		}
		delete(w.entries, path)
		// Reuse the observation with the same verified digest at the new name.
		if info, e := os.Lstat(dest); e == nil && sameFile(old.info, info) {
			old.info = info
			w.entries[dest] = old
		}
		result.Renamed++
	}
	return result
}
func renamePDF(ctx context.Context, path string, expected os.FileInfo, digest, base string) (string, error) {
	dir := filepath.Dir(path)
	if WatchDirectory(dir) != nil || !plainPath(path) || filepath.Base(base) != base || strings.ContainsAny(base, `<>:"/\|?*`) || base == "" || len([]rune(base)) > 120 {
		return "", ErrRead
	}
	f, e := openRename(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil || !sameFile(before, expected) || !before.Mode().IsRegular() || before.Size() > domain.MaxPDFBytes {
		return "", ErrChanging
	}
	h := sha256.New()
	n, e := io.Copy(h, &cancelReader{ctx, io.LimitReader(f, domain.MaxPDFBytes+1)})
	if e != nil || n != before.Size() || hex.EncodeToString(h.Sum(nil)) != digest {
		return "", ErrChanging
	}
	after, e := f.Stat()
	if e != nil || !sameFile(before, after) {
		return "", ErrChanging
	}
	for i := 1; i <= 1000; i++ {
		name := base + ".pdf"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).pdf", base, i)
		}
		dest := filepath.Join(dir, name)
		if _, e := os.Lstat(dest); e == nil {
			continue
		} else if !os.IsNotExist(e) {
			return "", e
		}
		current, e := os.Lstat(path)
		if e != nil || !sameFile(before, current) || !plainPath(path) || WatchDirectory(dir) != nil || ctx.Err() != nil {
			return "", ErrChanging
		}
		if e = moveOpenFile(f, path, dest); e == nil {
			return dest, nil
		}
		if errors.Is(e, os.ErrExist) {
			continue
		}
		return "", e
	}
	return "", os.ErrExist
}
