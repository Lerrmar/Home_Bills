package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func TestFinishWatchNamesAfterRecognition(t *testing.T) {
	db, e := storage.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	svc := New(db)
	ctx := context.Background()
	folder := t.TempDir()
	settings := domain.WatchSettings{Enabled: true, Folder: folder, IntervalSeconds: 60}
	if _, e = svc.SaveWatchSettings(settings); e != nil {
		t.Fatal(e)
	}
	prefix := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"
	data := []byte(prefix + fmt.Sprintf("xref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(prefix)))
	original := filepath.Join(folder, "download.pdf")
	if e = os.WriteFile(original, data, 0600); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	for _, at := range []time.Time{now, now.Add(importer.QuietPeriod)} {
		if _, e = svc.watcher.Scan(ctx, folder, at, func(n string, b []byte) (int64, bool, error) { return db.ImportWatchedDocument(ctx, n, b) }); e != nil {
			t.Fatal(e)
		}
	}
	docs, e := db.Documents(ctx)
	if e != nil || len(docs) != 1 {
		t.Fatal(e)
	}
	d := docs[0]
	if name := svc.DocumentExportName(d.ID); name != "На проверку — "+d.SHA256[:12]+".pdf" {
		t.Fatalf("draft export name: %q", name)
	}
	if name := svc.DocumentExportName(999999); name != "HomeBills.pdf" {
		t.Fatalf("unknown export name: %q", name)
	}
	if note, e := svc.FinishWatchNames(); e != nil || note != "" {
		t.Fatal(note, e)
	}
	p, e := db.SaveProperty(ctx, domain.Property{Name: "Квартира", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := db.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "TEST", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(100)
	if e = db.LinkDocument(ctx, domain.DocumentLink{ID: d.ID, PropertyID: &p, AccountID: &a, Period: "2026-11", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	if name := svc.DocumentExportName(d.ID); name != "11.2026 — Квартира — Resident ID.pdf" {
		t.Fatalf("confirmed export name: %q", name)
	}
	if note, e := svc.FinishWatchNames(); e != nil || !strings.Contains(note, "переименовано: 1") {
		t.Fatal(note, e)
	}
	if _, e = os.Stat(original); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(filepath.Join(folder, "11.2026 — Квартира — Resident ID.pdf")); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	if b, e := db.DocumentBytes(ctx, d.ID); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	if docs, e = db.Documents(ctx); e != nil || len(docs) != 1 || docs[0].OriginalName != "download.pdf" {
		t.Fatal(e)
	}
	if note, e := svc.FinishWatchNames(); e != nil || note != "" {
		t.Fatal(note, e)
	}
}
