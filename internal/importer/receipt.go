package importer

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

var ErrReceiptFormat = errors.New("Чек должен быть корректным PDF, PNG или JPEG (до 25 МБ)")

// CheckReceipt validates the type, size and image bounds; PDF has the same
// bounded preflight as invoices. The original bytes are never rewritten.
func CheckReceipt(name string, data []byte) (string, error) {
	if len(data) == 0 || len(data) > domain.MaxPDFBytes {
		return "", ErrReceiptFormat
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		if CheckPDF(data) == nil {
			return "application/pdf", nil
		}
	case ".png", ".jpg", ".jpeg":
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		ext := strings.ToLower(filepath.Ext(name))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
			return "", ErrReceiptFormat
		}
		if !(format == "png" && ext == ".png" || format == "jpeg" && (ext == ".jpg" || ext == ".jpeg")) {
			return "", ErrReceiptFormat
		}
		if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
			return "", ErrReceiptFormat
		}
		return "image/" + format, nil
	}
	return "", ErrReceiptFormat
}
func ReadReceipt(ctx context.Context, path string) ([]byte, string, error) {
	if !LocalPath(path) {
		return nil, "", ErrRead
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > domain.MaxPDFBytes {
		return nil, "", ErrRead
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", ErrRead
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, "", ErrRead
	}
	if err = ctx.Err(); err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, domain.MaxPDFBytes+1))
	if err != nil {
		return nil, "", ErrRead
	}
	if err = ctx.Err(); err != nil {
		return nil, "", err
	}
	mime, err := CheckReceipt(path, data)
	return data, mime, err
}
