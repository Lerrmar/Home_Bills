package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"os"
	"path/filepath"
	"testing"
)

func TestImportBatchAndPreview(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	svc := New(s)
	prefix := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"
	data := []byte(prefix + fmt.Sprintf("xref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(prefix)))
	p := filepath.Join(dir, "demo.pdf")
	bad := filepath.Join(dir, "bad.pdf")
	if err = os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(bad, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := svc.ImportPaths([]string{bad, p, p, filepath.Join(dir, "missing.pdf")})
	if err != nil || r.Added != 1 || r.Duplicates != 1 || r.Failed != 2 {
		t.Fatal(r, err)
	}
	docs, err := svc.GetDocuments()
	if err != nil || len(docs) != 1 {
		t.Fatal(docs, err)
	}
	raw, err := svc.PreviewDocument(docs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || !bytes.Equal(data, got) {
		t.Fatal(err)
	}
	if _, err = New(nil).ImportPaths(nil); err == nil {
		t.Fatal("missing DB")
	}
}

func TestRenderPaymentQRRejectsConflictingRaw(t *testing.T) {
	raw := "ST00012|Name=Resident ID|PersAcc=00001|PaymPeriod=012025|Sum=10000|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"
	q := paymentqr.Parse(domain.QRInput{Page: 1, Text: raw})
	d := domain.Document{Amount: q.Amount, Period: "2025-01", QR: domain.QRAnalysis{Status: "found", Codes: []domain.PaymentQR{q}}}
	if result, err := renderPaymentQR(d, "00001", "residentid"); err != nil || result == "" {
		t.Fatal("valid QR", err)
	}
	d.QR.Codes[0].Raw = raw + "|Sum=99"
	if result, err := renderPaymentQR(d, "00001", "residentid"); err != nil || result != "" {
		t.Fatal("conflicting raw", err)
	}
}
