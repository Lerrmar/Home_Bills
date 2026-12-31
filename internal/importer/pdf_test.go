package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func sample() []byte {
	body := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"
	return []byte(body + fmt.Sprintf("xref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<< /Root 1 0 R /Size 2 >>\nstartxref\n%d\n%%%%EOF\n", len(body)))
}
func TestPDFPreflight(t *testing.T) {
	if err := CheckPDF(sample()); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, []byte("not pdf"), []byte("%PDF-1.4\n%%EOF"), sample()[:20], []byte(strings.Replace(string(sample()), "xref\n0", "oops\n0", 1))} {
		if CheckPDF(bad) == nil {
			t.Fatal("broken PDF accepted")
		}
	}
	if CheckPDF(make([]byte, domain.MaxPDFBytes+1)) != ErrTooLarge {
		t.Fatal("size cap")
	}
}
func TestReadAndFolder(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "Тест.PDF")
	if err := os.WriteFile(p, sample(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPDF(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPDF(context.Background(), "relative.pdf"); err == nil {
		t.Fatal("relative accepted")
	}
	if _, err := ReadPDF(context.Background(), dir); err == nil {
		t.Fatal("directory accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "child", "nested.pdf"), sample(), 0600); err != nil {
		t.Fatal(err)
	}
	paths, truncated, err := FolderPDFs(dir)
	if err != nil || truncated || len(paths) != 1 || paths[0] != p {
		t.Fatalf("folder %v %v %v", paths, truncated, err)
	}
	for i := 0; i < domain.MaxImportFiles; i++ {
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("demo-%03d.pdf", i)), sample(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	paths, truncated, err = FolderPDFs(dir)
	if err != nil || !truncated || len(paths) != domain.MaxImportFiles {
		t.Fatal("batch limit")
	}
}

func TestKnownExportTrailer(t *testing.T) {
	b := append(sample(), []byte(`{"result":{"code":0,"message":null},"responseObject":[]}`)...)
	if err := CheckPDF(b); err != nil {
		t.Fatal(err)
	}
	if err := CheckPDF(append(sample(), []byte("arbitrary trailer")...)); err == nil {
		t.Fatal("accepted arbitrary trailing bytes")
	}
}
