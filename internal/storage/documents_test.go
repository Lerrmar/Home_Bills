package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

func demoPDF(note string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 4 0 R >>", "<< /Length 0 >>\nstream\n\nendstream"}
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	fmt.Fprintf(&b, "%% %s\n", note)
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, o := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), x)
	return b.Bytes()
}
func TestUpgradeV2PreservesCatalog(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range migrationFiles[:2] {
		b, e := migrations.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	if _, err = db.Exec("UPDATE preferences SET theme='dark',period='2026-11'; INSERT INTO properties(id,name) VALUES(9,'Demo property'); INSERT INTO accounts(property_id,provider_id,external_account_number) VALUES(9,1,'000-DEMO'); PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	p, err := s.Preferences(ctx)
	if err != nil || p.Theme != "dark" || p.Period != "2026-11" {
		t.Fatal(p, err)
	}
	c, err := s.Catalog(ctx)
	if err != nil || len(c.Accounts) != 1 || c.Accounts[0].Number != "000-DEMO" || len(c.Providers) != 4 {
		t.Fatal(c, err)
	}
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 0 {
		t.Fatal(docs, err)
	}
}
func TestDocumentLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := s.SaveProperty(ctx, domain.Property{Name: "Demo A", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.SaveProperty(ctx, domain.Property{Name: "Demo B", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAccount(ctx, domain.Account{PropertyID: p1, ProviderID: 1, Number: "000-DEMO", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	pdf := demoPDF("synthetic 1")
	id, dup, err := s.ImportDocument(ctx, "demo.pdf", pdf)
	if err != nil || dup {
		t.Fatal(id, dup, err)
	}
	again, dup, err := s.ImportDocument(ctx, "renamed.pdf", pdf)
	if err != nil || !dup || again != id {
		t.Fatal(again, dup, err)
	}
	rev, dup, err := s.ImportDocument(ctx, "demo.pdf", demoPDF("synthetic 2"))
	if err != nil || dup || rev == id {
		t.Fatal(rev, dup, err)
	}
	if _, _, err = s.ImportDocument(ctx, "corrupt.pdf", []byte("broken")); err == nil {
		t.Fatal("broken accepted")
	}
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p2, AccountID: &a}); !errors.Is(err, domain.ErrDocumentLink) {
		t.Fatal(err)
	}
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p1, AccountID: &a, Period: "2026-11"}); err != nil {
		t.Fatal(err)
	}
	if err = s.LinkDocument(ctx, domain.DocumentLink{ID: rev, PropertyID: &p1, AccountID: &a, Period: "2026-11"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveAccount(ctx, domain.Account{ID: a, PropertyID: p2, ProviderID: 1, Number: "000-DEMO", Active: true}); !errors.Is(err, domain.ErrAccountHasDocuments) {
		t.Fatal(err)
	}
	if err = s.SetDocumentActive(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if _, dup, err = s.ImportDocument(ctx, "renamed.pdf", pdf); !dup || err != nil {
		t.Fatal(dup, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 2 {
		t.Fatal(docs, err)
	}
	d := docs[1]
	digest := fmt.Sprintf("%x", sha256.Sum256(pdf))
	if d.ID != id || d.Active || d.OriginalName != "demo.pdf" || d.SHA256 != digest || *d.PropertyID != p1 || *d.AccountID != a || d.Period != "2026-11" {
		t.Fatal(d)
	}
	got, err := s.DocumentBytes(ctx, id)
	if err != nil || !bytes.Equal(got, pdf) {
		t.Fatal("not exact", err)
	}
	if err = s.SetDocumentActive(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE document_blobs SET content=? WHERE document_id=?", demoPDF("tamper"), id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DocumentBytes(ctx, id); err == nil {
		t.Fatal("corrupt archive accepted")
	}
}
func TestConcurrentDuplicate(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	out := make(chan bool, 8)
	data := demoPDF("concurrent")
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, dup, e := s.ImportDocument(ctx, "x.pdf", data)
			if e != nil {
				t.Error(e)
				return
			}
			out <- dup
		}()
	}
	wg.Wait()
	close(out)
	n := 0
	for dup := range out {
		if !dup {
			n++
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}
func TestDocumentImportRollback(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.Exec("CREATE TRIGGER reject_blob BEFORE INSERT ON document_blobs BEGIN SELECT RAISE(ABORT,'test'); END;"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.ImportDocument(ctx, "x.pdf", demoPDF("rollback")); err == nil {
		t.Fatal("expected failure")
	}
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 0 {
		t.Fatal(docs, err)
	}
}

func TestMigrationThreeRollsBack(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, path := range migrationFiles[:2] {
		body, e := migrations.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(body)); e != nil {
			t.Fatal(e)
		}
	}
	if _, err = db.Exec("PRAGMA user_version=2; CREATE TABLE document_blobs(id INTEGER PRIMARY KEY);"); err != nil {
		t.Fatal(err)
	}
	if err = migrate(context.Background(), db); err == nil {
		t.Fatal("expected conflict")
	}
	var v, n int
	if err = db.QueryRow("PRAGMA user_version").Scan(&v); err != nil || v != 2 {
		t.Fatal(v, err)
	}
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='documents'").Scan(&n); err != nil || n != 0 {
		t.Fatal("partial migration", n, err)
	}
}

func TestUpgradeV3AndReviewVersions(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range migrationFiles[:3] {
		b, e := migrations.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	raw := demoPDF("migration")
	hash := sha256.Sum256(raw)
	if _, err = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'000001'); PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO documents(id,sha256,original_name,size,imported_at,source,account_id,period) VALUES(1,?,?,?,?, 'manual',1,'2026-11')", fmt.Sprintf("%x", hash), "demo.pdf", len(raw), "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO document_blobs(document_id,content) VALUES(1,?)", raw); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 1 || docs[0].Amount != nil || docs[0].Confirmed || docs[0].Recognition.Status != "pending" || docs[0].Period != "2026-11" {
		t.Fatal(docs, err)
	}
	got, err := s.DocumentBytes(ctx, 1)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal(err)
	}
	one := int64(1)
	zero := int64(0)
	other := int64(12345)
	if err = s.SaveRecognition(ctx, 1, domain.Recognition{Status: "recognized", Provider: "residentid", Account: "000001", Period: "2026-11", Amount: &other}); err != nil {
		t.Fatal(err)
	}
	l := domain.DocumentLink{ID: 1, PropertyID: &one, AccountID: &one, Period: "2026-11", Confirmed: true, Preferred: true, Amount: &zero}
	if err = s.LinkDocument(ctx, l); err != nil {
		t.Fatal(err)
	}
	id, _, err := s.ImportDocument(ctx, "revision.pdf", demoPDF("revision"))
	if err != nil {
		t.Fatal(err)
	}
	l.ID = id
	l.Amount = &other
	if err = s.LinkDocument(ctx, l); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveRecognition(ctx, id, domain.Recognition{Status: "manual"}); err != nil {
		t.Fatal(err)
	}
	docs, err = s.Documents(ctx)
	if err != nil || !docs[0].Preferred || !docs[0].Confirmed || *docs[0].Amount != other || docs[1].Preferred || !docs[1].Confirmed || *docs[1].Amount != 0 {
		t.Fatal(docs, err)
	}
	if err = s.SetDocumentActive(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	docs, _ = s.Documents(ctx)
	if docs[0].Preferred || docs[0].Active {
		t.Fatal(docs)
	}
	l.ID = 1
	l.Amount = nil
	if err = s.LinkDocument(ctx, l); err == nil {
		t.Fatal("confirmed unknown")
	}
}

func TestQRMigrationAndRecognitionPreserveConfirmed(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "homebills.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range migrationFiles[:4] {
		b, e := migrations.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	raw := demoPDF("migration qr")
	hash := sha256.Sum256(raw)
	if _, err = db.Exec("INSERT INTO properties(id,name) VALUES(1,'Demo'); INSERT INTO accounts(id,property_id,provider_id,external_account_number) VALUES(1,1,1,'000001'); PRAGMA user_version=4"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO documents(id,sha256,original_name,size,imported_at,source,account_id,period,amount,confirmed,preferred) VALUES(1,?,?,?,?, 'manual',1,'2026-11',100,1,1)", fmt.Sprintf("%x", hash), "demo.pdf", len(raw), "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO document_blobs(document_id,content) VALUES(1,?)", raw); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	docs, err := s.Documents(ctx)
	if err != nil || len(docs) != 1 || docs[0].QR.Status != "pending" || !docs[0].Confirmed || !docs[0].Preferred {
		t.Fatal("migration lost previous data", err)
	}
	a := domain.QRAnalysis{Status: "found", Codes: []domain.PaymentQR{{Format: "ST00012", Page: 1, Fields: map[string]string{"persacc": "000001"}}}, Warnings: []string{"synthetic warning"}}
	if err = s.SaveRecognitionQR(ctx, 1, domain.Recognition{Status: "partial"}, a); err != nil {
		t.Fatal(err)
	}
	docs, err = s.Documents(ctx)
	if err != nil || docs[0].QR.Status != "found" || docs[0].QR.Codes[0].Fields["persacc"] != "000001" || !docs[0].Confirmed || !docs[0].Preferred || *docs[0].Amount != 100 {
		t.Fatal("QR save altered confirmed fields", err)
	}
	got, err := s.DocumentBytes(ctx, 1)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("original changed", err)
	}
}

func TestConfirmedAccountIdentityImmutable(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.SaveProperty(ctx, domain.Property{Name: "Synthetic", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "000001", Namespace: "A", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "test.pdf", demoPDF("identity"))
	if e != nil {
		t.Fatal(e)
	}
	amount := int64(10000)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2026-01", Amount: &amount, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	base := domain.Account{ID: a, PropertyID: p, ProviderID: 1, Number: "000001", Namespace: "A", Active: true}
	for _, change := range []func(*domain.Account){func(a *domain.Account) { a.Number = "000002" }, func(a *domain.Account) { a.ProviderID = 2 }, func(a *domain.Account) { a.Namespace = "B" }} {
		edit := base
		change(&edit)
		if _, e = s.SaveAccount(ctx, edit); !errors.Is(e, domain.ErrAccountHasDocuments) {
			t.Fatal("identity edit accepted", e)
		}
	}
	if e = s.SetDocumentActive(ctx, id, false); e != nil {
		t.Fatal(e)
	}
	edit := base
	edit.Number = "000009"
	if _, e = s.SaveAccount(ctx, edit); !errors.Is(e, domain.ErrAccountHasDocuments) {
		t.Fatal("hidden document did not protect identity", e)
	}
	base.Label = "New label"
	if _, e = s.SaveAccount(ctx, base); e != nil {
		t.Fatal(e)
	}
	c, e := s.Catalog(ctx)
	if e != nil || c.Accounts[0].Number != "000001" || c.Accounts[0].Label != "New label" {
		t.Fatal(c, e)
	}
}

func TestBillingSnapshotKeepsQRDetailsOnDemand(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("summary"))
	if e != nil {
		t.Fatal(e)
	}
	q := domain.QRAnalysis{Status: "found", Codes: []domain.PaymentQR{{Format: "url", Page: 1, Raw: "https://example.invalid/synthetic", Fields: map[string]string{"test": "data"}}}}
	if e = s.SaveRecognitionQR(ctx, id, domain.Recognition{Status: "unknown"}, q); e != nil {
		t.Fatal(e)
	}
	snap, e := s.BillingSnapshot(ctx)
	if e != nil || len(snap.Documents) != 1 {
		t.Fatal(snap, e)
	}
	c := snap.Documents[0].QR.Codes[0]
	if c.Raw != "" || !c.HasRaw || len(c.Fields) != 0 {
		t.Fatal(c)
	}
	full, e := s.DocumentQR(ctx, id)
	if e != nil || full.Codes[0].Raw != q.Codes[0].Raw || full.Codes[0].Fields["test"] != "data" {
		t.Fatal(full, e)
	}
}

func TestCompactQRMatchesFullValidatedProjection(t *testing.T) {
	for _, raw := range []string{
		`{"status":"found","codes":[{"format":"url","page":1,"raw":"https://example.invalid/a","fields":{"name":"synthetic"},"issues":["example"]}],"warnings":[]}`,
		`{"status":"found","codes":[{"format":"url","page":1,"raw":"escaped\u0020value"}]}`,
		`{"status":"found","codes":[{"format":"url","page":1,"raw":null}]}`,
		`{"status":"found","codes":null}`,
		`{"status":"found","codes":[{"format":"url","page":1,"raw":42}]}`,
		`{"status":"found","codes":[{"format":"url","page":1,"raw":"test","fields":{"x":42}}]}`,
		`{"status":"found","codes":[{"format":"url","page":1,"raw":"` + strings.Repeat("x", 8193) + `"}]}`,
	} {
		full := safeQR(raw)
		for i := range full.Codes {
			c := &full.Codes[i]
			c.HasRaw = c.Raw != ""
			c.Raw = ""
			c.Fields = nil
			c.Issues = nil
		}
		compact := compactQR([]byte(raw))
		if !reflect.DeepEqual(full, compact) {
			t.Fatalf("projection mismatch: full=%+v compact=%+v", full, compact)
		}
	}
}
