package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestWatchRenameNames(t *testing.T) {
	hash := strings.Repeat("a", 64)
	if got := WatchName("2026-05", "Квартира", "Resident ID", hash, true); got != "05.2026 — Квартира — Resident ID" {
		t.Fatal(got)
	}
	if got := WatchName("2026-11", "Квартира / 1", "Resident ID", hash, true); got != "11.2026 — Квартира 1 — Resident ID" {
		t.Fatal(got)
	}
	if got := WatchName("2026-13", "Квартира", "Resident ID", hash, true); got != "На проверку — aaaaaaaaaaaa" {
		t.Fatal(got)
	}
	if got := WatchName("2026-11", "Квартира", "Resident ID", hash, false); got != "На проверку — aaaaaaaaaaaa" {
		t.Fatal(got)
	}
	if !matchesWatchName("11.2026 — Квартира (2).PDF", "11.2026 — Квартира") || matchesWatchName("11.2026 — Квартира (bad).pdf", "11.2026 — Квартира") {
		t.Fatal("matching")
	}
}

func TestWatchRenameCollisionReviewAndReplacement(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	now := time.Now()
	data := watchPDF("one")
	p := filepath.Join(dir, "bill.pdf")
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	var w Watcher
	ids := map[string]int64{}
	scan := func(at time.Time) {
		t.Helper()
		_, e := w.Scan(ctx, dir, at, func(_ string, b []byte) (int64, bool, error) {
			h := fmt.Sprintf("%x", sha256.Sum256(b))
			if id := ids[h]; id > 0 {
				return id, true, nil
			}
			id := int64(len(ids) + 1)
			ids[h] = id
			return id, false, nil
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	scan(now)
	scan(now.Add(QuietPeriod))
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	if r := w.RenameProcessed(ctx, dir, nil); r.Renamed != 0 {
		t.Fatal(r)
	}
	review := WatchName("", "", "", hash, false)
	if r := w.RenameProcessed(ctx, dir, map[string]string{hash: review}); r.Renamed != 1 || r.Failed != 0 {
		t.Fatal(r)
	}
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("original name not freed", e)
	}
	read := func(name string, want []byte) {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil || !bytes.Equal(b, want) {
			t.Fatal(name, e)
		}
	}
	read(review+".pdf", data)
	base := WatchName("2026-11", "Test", "Provider", hash, true)
	existing := watchPDF("existing version")
	if e := os.WriteFile(filepath.Join(dir, base+".pdf"), existing, 0600); e != nil {
		t.Fatal(e)
	}
	if r := w.RenameProcessed(ctx, dir, map[string]string{hash: base}); r.Renamed != 1 {
		t.Fatal(r)
	}
	read(base+".pdf", existing)
	read(base+" (2).pdf", data)
	if r := w.RenameProcessed(ctx, dir, map[string]string{hash: base}); r.Renamed != 0 {
		t.Fatal(r)
	}
	// Simulate restart, renamed copies are still deduplicated.
	w = Watcher{}
	scan(now.Add(2 * QuietPeriod))
	scan(now.Add(3 * QuietPeriod))
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	if r := w.RenameProcessed(ctx, dir, map[string]string{hash: base}); r.Renamed != 0 {
		t.Fatal(r)
	}
	newData := watchPDF("new download")
	if e := os.WriteFile(p, newData, 0600); e != nil {
		t.Fatal(e)
	}
	scan(now.Add(4 * QuietPeriod))
	scan(now.Add(5 * QuietPeriod))
	newHash := fmt.Sprintf("%x", sha256.Sum256(newData))
	// Changed file after observation must not be renamed using stale metadata.
	replaced := watchPDF("replacement!")
	if e := os.WriteFile(p, replaced, 0600); e != nil {
		t.Fatal(e)
	}
	if r := w.RenameProcessed(ctx, dir, map[string]string{newHash: base}); r.Renamed != 0 || r.Failed != 1 {
		t.Fatal(r)
	}
	read("bill.pdf", replaced)
}

func TestWatchRenameRequiresExactDigest(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.pdf")
	b := watchPDF("first")
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	info, e := os.Lstat(p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = renamePDF(context.Background(), p, info, strings.Repeat("0", 64), "11.2026 — Test — Provider"); e == nil {
		t.Fatal("wrong hash renamed")
	}
	if actual, e := os.ReadFile(p); e != nil || !bytes.Equal(actual, b) {
		t.Fatal(e)
	}
}

func TestWatchRenameLegacyMonthName(t *testing.T) {
	dir := t.TempDir()
	data := watchPDF("legacy name")
	old := filepath.Join(dir, "Май 2026 — Test — Provider.pdf")
	if e := os.WriteFile(old, data, 0600); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	now := time.Now()
	var w Watcher
	for _, at := range []time.Time{now, now.Add(QuietPeriod)} {
		if _, e := w.Scan(ctx, dir, at, func(_ string, b []byte) (int64, bool, error) { return 1, true, nil }); e != nil {
			t.Fatal(e)
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	base := WatchName("2026-05", "Test", "Provider", digest, true)
	names := map[string]string{digest: base}
	if r := w.RenameProcessed(ctx, dir, names); r.Renamed != 1 || r.Failed != 0 {
		t.Fatal(r)
	}
	if _, e := os.Stat(old); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "05.2026 — Test — Provider.pdf")); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	if r := w.RenameProcessed(ctx, dir, names); r.Renamed != 0 {
		t.Fatal(r)
	}
}
