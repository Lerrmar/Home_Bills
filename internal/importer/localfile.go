package importer

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func WriteNewFile(path string, write func(io.Writer) error) error {
	if !LocalPath(path) || WatchDirectory(filepath.Dir(path)) != nil {
		return ErrRead
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("Выберите новое имя локального файла")
	}
	e = write(f)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = os.Remove(path)
	}
	return e
}

// CopyStableFile copies a selected local regular file without following links.
func CopyStableFile(ctx context.Context, path string, w io.Writer) error {
	if !LocalPath(path) || WatchDirectory(filepath.Dir(path)) != nil || !plainPath(path) {
		return ErrRead
	}
	before, e := os.Lstat(path)
	if e != nil || !before.Mode().IsRegular() {
		return ErrRead
	}
	f, e := openStable(path)
	if e != nil {
		return e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !sameFile(before, opened) {
		return ErrChanging
	}
	n, e := io.Copy(w, &cancelReader{ctx, f})
	if e != nil {
		return e
	}
	after, e := os.Lstat(path)
	if e != nil || n != before.Size() || !sameFile(before, after) || !plainPath(path) {
		return ErrChanging
	}
	return nil
}

type cancelReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *cancelReader) Read(b []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	return c.r.Read(b)
}

// ValidateLocalFile checks a storage path before SQLite opens it. A missing file
// is permitted for a new database; existing links, devices and reparse points are not.
func ValidateLocalFile(path string) error {
	if !LocalPath(path) || WatchDirectory(filepath.Dir(path)) != nil {
		return ErrRead
	}
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil || !info.Mode().IsRegular() || !plainPath(path) {
		return ErrRead
	}
	return nil
}

// WriteNewFileAtomic publishes only a completed, synced file. A process crash
// may leave a uniquely named .part, never a backup with the final extension.
func WriteNewFileAtomic(path string, write func(io.Writer) error) error {
	if !LocalPath(path) || WatchDirectory(filepath.Dir(path)) != nil {
		return ErrRead
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".homebills-*.part")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	e = write(f)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return PublishNewFile(tmp, path)
}

// PublishNewFile moves a closed, synced temporary file without replacing an
// existing destination. Source and target must be in the same local directory.
func PublishNewFile(tmp, path string) error {
	if !LocalPath(tmp) || !LocalPath(path) || filepath.Dir(tmp) != filepath.Dir(path) || WatchDirectory(filepath.Dir(path)) != nil {
		return ErrRead
	}
	f, e := openRename(tmp)
	if e != nil {
		return e
	}
	defer f.Close()
	return moveOpenFile(f, tmp, path)
}
