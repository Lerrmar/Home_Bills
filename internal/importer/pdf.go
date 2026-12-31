// Package importer implements bounded local PDF ingestion. It never interprets
// PDF actions, extracts attachments, or contacts a provider.
package importer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

var (
	ErrTooLarge   = errors.New("PDF превышает 25 МБ")
	ErrInvalidPDF = errors.New("Файл не является PDF или повреждён (заголовок / таблица ссылок / конец файла)")
	ErrRead       = errors.New("Не удалось прочитать обычный локальный файл")
)
var header = regexp.MustCompile(`^%PDF-[12]\.[0-9](\r|\n|[ \t])`)
var xrefObject = regexp.MustCompile(`^[0-9]+[ \t\r\n]+[0-9]+[ \t\r\n]+obj\b`)

// CheckPDF is deliberately a bounded structural preflight, not a full parser.
// PDF.js separately parses and renders pages on explicit preview.
func CheckPDF(data []byte) error {
	if len(data) > domain.MaxPDFBytes {
		return ErrTooLarge
	}
	if !header.Match(data) {
		return ErrInvalidPDF
	}
	tail := bytes.TrimRight(data, "\x00\t\n\r\f ")
	if !bytes.HasSuffix(tail, []byte("%%EOF")) {
		// Some EPD exports append a fixed successful empty-response marker.
		// Accept only this known suffix after an otherwise valid EOF/xref.
		// The byte slice itself is never altered; SHA-256 covers the entire file.
		suffix := []byte(`{"result":{"code":0,"message":null},"responseObject":[]}`)
		if !bytes.HasSuffix(tail, suffix) {
			return ErrInvalidPDF
		}
		tail = bytes.TrimRight(tail[:len(tail)-len(suffix)], "\t\n\r\f ")
		if !bytes.HasSuffix(tail, []byte("%%EOF")) {
			return ErrInvalidPDF
		}
	}
	tail = tail[:len(tail)-5]
	i := bytes.LastIndex(tail, []byte("startxref"))
	if i < 0 || len(tail)-i > 128 {
		return ErrInvalidPDF
	}
	x, err := strconv.ParseInt(string(bytes.TrimSpace(tail[i+9:])), 10, 64)
	if err != nil || x <= 0 || x >= int64(i) {
		return ErrInvalidPDF
	}
	target := data[x:int64(i)]
	if bytes.HasPrefix(target, []byte("xref")) && len(target) > 4 && bytes.ContainsRune([]byte(" \t\r\n"), rune(target[4])) {
		return nil
	}
	if len(target) > 4096 {
		target = target[:4096]
	}
	if xrefObject.Match(target) && bytes.Contains(target, []byte("/XRef")) && bytes.Contains(target, []byte("stream")) {
		return nil
	}
	return ErrInvalidPDF
}

func IsPDF(name string) bool { return strings.EqualFold(filepath.Ext(name), ".pdf") }
func LocalPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, `\\`) && !strings.HasPrefix(path, "//")
}
func DisplayName(path string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, filepath.Base(path))
	if !utf8.ValidString(name) {
		name = strings.ToValidUTF8(name, "?")
	}
	if name == "" || name == "." {
		return "PDF"
	}
	if n := []rune(name); len(n) > 240 {
		name = string(n[:240])
	}
	return name
}
func ReadPDF(ctx context.Context, path string) ([]byte, error) {
	if !LocalPath(path) || !IsPDF(path) {
		return nil, ErrRead
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrRead
	}
	if info.Size() > domain.MaxPDFBytes {
		return nil, ErrTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrRead
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, ErrRead
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, domain.MaxPDFBytes+1))
	if err != nil {
		return nil, ErrRead
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = CheckPDF(data); err != nil {
		return nil, err
	}
	return data, nil
}

// FolderPDFs reads only the selected directory (not recursive), without following
// symbolic links, and bounds enumeration as well as the returned batch.
func FolderPDFs(path string) ([]string, bool, error) {
	if !LocalPath(path) {
		return nil, false, ErrRead
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, false, ErrRead
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false, ErrRead
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, false, ErrRead
	}
	paths := []string{}
	for scanned := 0; scanned < 10000; {
		entries, e := f.ReadDir(256)
		scanned += len(entries)
		for _, entry := range entries {
			if entry.IsDir() || !IsPDF(entry.Name()) {
				continue
			}
			if len(paths) == domain.MaxImportFiles {
				return paths, true, nil
			}
			paths = append(paths, filepath.Join(path, entry.Name()))
		}
		if e == io.EOF {
			return paths, false, nil
		}
		if e != nil {
			return nil, false, ErrRead
		}
	}
	return paths, true, nil
}
