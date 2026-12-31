package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func watchPDF(note string) []byte {
	prefix := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n% " + note + "\n"
	return []byte(prefix + fmt.Sprintf("xref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(prefix)))
}
func TestWatcherStabilityAndReplacement(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "test.PDF")
	now := time.Now().Add(10 * time.Second)
	if err := os.WriteFile(p, []byte("%PDF-1.4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.crdownload"), watchPDF("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	_ = os.Mkdir(sub, 0700)
	_ = os.WriteFile(filepath.Join(sub, "nested.pdf"), watchPDF("nested"), 0600)
	var w Watcher
	calls := 0
	scan := func(at time.Time) WatchResult {
		r, e := w.Scan(context.Background(), dir, at, func(_ string, b []byte) (int64, bool, error) {
			calls++
			if CheckPDF(b) != nil {
				t.Fatal("invalid imported")
			}
			return int64(calls), false, nil
		})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	if r := scan(now); r.Waiting != 1 || calls != 0 {
		t.Fatal(r, calls)
	}
	if r := scan(now.Add(QuietPeriod)); r.Waiting != 1 || calls != 0 {
		t.Fatal(r, calls)
	}
	if e := os.WriteFile(p, watchPDF("complete"), 0600); e != nil {
		t.Fatal(e)
	}
	if r := scan(now.Add(2 * QuietPeriod)); r.Waiting != 1 || calls != 0 {
		t.Fatal(r, calls)
	}
	if r := scan(now.Add(3 * QuietPeriod)); r.Report.Added != 1 || calls != 1 {
		t.Fatal(r, calls)
	}
	if r := scan(now.Add(4 * QuietPeriod)); len(r.Report.Items) != 0 || calls != 1 {
		t.Fatal(r, calls)
	}
	if e := os.WriteFile(p, watchPDF("new version"), 0600); e != nil {
		t.Fatal(e)
	}
	scan(now.Add(5 * QuietPeriod))
	if r := scan(now.Add(6 * QuietPeriod)); r.Report.Added != 1 || calls != 2 {
		t.Fatal(r, calls)
	}
}
func TestWatchRejectsSymlink(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, "target")
	_ = os.Mkdir(target, 0700)
	link := filepath.Join(parent, "link")
	if e := os.Symlink(target, link); e != nil {
		t.Skip("symlink not available")
	}
	if WatchDirectory(link) == nil {
		t.Fatal("accepted linked folder")
	}
}
