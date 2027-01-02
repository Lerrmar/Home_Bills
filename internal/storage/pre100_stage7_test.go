package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage7LateConflict(t *testing.T) {
	ctx := context.Background()
	cases := []struct{ name, base, conflict, raw string }{
		{"EPD late conflicting charge", "АО ЕИРЦ ЛО\nСЧЁТ НА ОПЛАТУ ПО ЛС 000234 Ноябрь 2026\nНачислено за период: 123,45 руб.\nИтого к оплате за ЖКУ: 456,78 руб.", "\nНачислено за период: 500,00 руб.", "ST00012|Name=ЕИРЦ ЛО|PersAcc=000234|PaymPeriod=112026|Sum=45678|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"},
		{"Resident late conflicting payable", "Resident ID\nЛ/с 00099\nНачислено за Ноябрь 2026 123,45\nВсего к оплате 456р 78к", "\nВсего к оплате 457р 78к", "ST00012|Name=Resident ID|PersAcc=00099|PaymPeriod=112026|Sum=45678|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, e := Open(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			// Negative control: conflict inside header must fail.
			near := recognition.Parse(c.base + c.conflict)
			if near.Amount != nil {
				t.Fatal("near conflict not rejected", near)
			}
			txt := c.base + strings.Repeat("\nСлужебная строка", 56) + c.conflict
			r := recognition.Parse(txt)
			q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: c.raw}})
			id, _, e := s.ImportDocument(ctx, c.name+".pdf", demoPDF(c.name))
			if e != nil {
				t.Fatal(e)
			}
			if e = s.RecognizeAndRoute(ctx, id, r, q, "г. Примерск, ул. Тестовая, д. 42, кв. 105"); e != nil {
				t.Fatal(e)
			}
			docs, e := s.Documents(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if len(docs) != 1 || docs[0].ID != id {
				t.Fatal("unexpected document list")
			}
			d := docs[0]
			if r.Amount != nil {
				t.Fatal("conflicting payable retained")
			}
			if d.Confirmed {
				t.Error("late explicit conflicting printed fields auto-confirm")
			}
		})
	}
}

func TestStage7DuplicateReceiptBackup(t *testing.T) {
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
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "00001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("invoice"))
	if e != nil {
		t.Fatal(e)
	}
	due := int64(10000)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &due, Accrued: &due, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	p1, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-01", Reference: "first"})
	if e != nil {
		t.Fatal(e)
	}
	p2, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-01", Reference: "second"})
	if e != nil {
		t.Fatal(e)
	}
	receipt := demoPDF("receipt")
	if e = s.AttachReceipt(ctx, p1, "receipt.pdf", receipt); e != nil {
		t.Fatal(e)
	}
	if e = s.AttachReceipt(ctx, p2, "receipt.pdf", receipt); !errors.Is(e, domain.ErrReceiptExists) {
		t.Fatal("ordinary duplicate not rejected", e)
	}
	path := filepath.Join(t.TempDir(), "synthetic.homebills")
	if e = s.Backup(ctx, path); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO payment_receipts SELECT ?,original_name,mime,sha256,size,content FROM payment_receipts WHERE payment_id=?", p2, p1); e != nil {
		t.Fatal(e)
	}
	db.Close()
	_, e = s.InspectBackup(ctx, path)
	t.Logf("preview err=%v", e)
	if e == nil {
		t.Error("duplicate receipt backup accepted")
	}
	_, e = s.Restore(ctx, path)
	t.Logf("restore err=%v", e)
	if e == nil {
		t.Error("duplicate receipt backup restored")
	}
	payments, e := s.Payments(ctx)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, p := range payments {
		if p.ReceiptName != "" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("expected one receipt, got %d", n)
	}
	_, _, got, e := s.ReceiptBytes(ctx, p1)
	if e != nil || !bytes.Equal(got, receipt) {
		t.Fatal("original receipt changed", e)
	}
	if e = s.VoidPayment(ctx, p1, "synthetic correction"); e != nil {
		t.Fatal(e)
	}
	if e = s.AttachReceipt(ctx, p2, "receipt.pdf", receipt); e != nil {
		t.Fatal("receipt reuse after void must work", e)
	}
	valid := filepath.Join(t.TempDir(), "valid.homebills")
	if e = s.Backup(ctx, valid); e != nil {
		t.Fatal(e)
	}
	if _, e = s.InspectBackup(ctx, valid); e != nil {
		t.Fatal("valid voided receipt reuse rejected", e)
	}
	if _, e = s.Restore(ctx, valid); e != nil {
		t.Fatal("valid backup rejected", e)
	}
}

func TestStage7RKSConflictingRows(t *testing.T) {
	ctx := context.Background()
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	base := "ООО РКС-энерго\nза ноябрь 2026г.\nЛицевой счет: 000456\nСумма к оплате\nстрока\n456,78 руб\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.11.2026 123,45 0,00 456,78"
	conflict := "\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.11.2026 200,00 0,00 999,00"
	txt := base + conflict
	r := recognition.Parse(txt)
	q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: "ST00012|Name=РКС-энерго|PersAcc=000456|PaymPeriod=112026|Sum=45678|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"}})
	id, _, e := s.ImportDocument(ctx, "rks.pdf", demoPDF("RKS conflicting rows"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RecognizeAndRoute(ctx, id, r, q, "г. Примерск, ул. Тестовая, д. 42, кв. 105"); e != nil {
		t.Fatal(e)
	}
	docs, e := s.Documents(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if len(docs) != 1 || docs[0].ID != id {
		t.Fatal("unexpected document list")
	}
	d := docs[0]
	if r.Amount != nil || r.Accrued != nil {
		t.Fatal("conflicting RKS totals retained")
	}
	if d.Confirmed {
		t.Error("conflicting repeated detail rows auto-confirmed")
	}
}

func TestStage7MalformedPNGAndPaymentLimitBackup(t *testing.T) {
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
	a, e := s.SaveAccount(ctx, domain.Account{PropertyID: p, ProviderID: 1, Number: "00001", Active: true})
	if e != nil {
		t.Fatal(e)
	}
	id, _, e := s.ImportDocument(ctx, "demo.pdf", demoPDF("invoice"))
	if e != nil {
		t.Fatal(e)
	}
	due := int64(10000)
	if e = s.LinkDocument(ctx, domain.DocumentLink{ID: id, PropertyID: &p, AccountID: &a, Period: "2025-01", Amount: &due, Accrued: &due, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	p1, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 3000, PaidOn: "2025-02-01", Reference: "first"})
	if e != nil {
		t.Fatal(e)
	}
	p2, e := s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 4000, PaidOn: "2025-02-01", Reference: "second"})
	if e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	if e = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 20))); e != nil {
		t.Fatal(e)
	}
	orig := b.Bytes()
	if e = s.AttachReceipt(ctx, p1, "receipt.png", orig); e != nil {
		t.Fatal(e)
	}
	cases := []struct {
		name   string
		mutate func(*sql.DB) error
	}{
		{"PNG header with truncated image", func(db *sql.DB) error {
			bad := orig[:40]
			if _, err := png.DecodeConfig(bytes.NewReader(bad)); err != nil {
				return fmt.Errorf("invalid control DecodeConfig: %w", err)
			}
			if _, err := png.Decode(bytes.NewReader(bad)); err == nil {
				return fmt.Errorf("invalid control Decode accepted")
			}
			_, err := db.Exec("UPDATE payment_receipts SET content=?,size=?,sha256=?", bad, len(bad), fmt.Sprintf("%x", sha256.Sum256(bad)))
			return err
		}},
		{"payment sum exceeds per-account-period bound", func(db *sql.DB) error {
			_, err := db.Exec("UPDATE payments SET amount=? WHERE id=?", domain.MaxAmount, p2)
			return err
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "synthetic.homebills")
			if e := s.Backup(ctx, path); e != nil {
				t.Fatal(e)
			}
			db, e := sql.Open("sqlite", path)
			if e != nil {
				t.Fatal(e)
			}
			if e = c.mutate(db); e != nil {
				t.Fatal(e)
			}
			db.Close()
			if _, e = s.InspectBackup(ctx, path); e == nil {
				t.Error("invalid backup accepted")
			}
			if _, e = s.Restore(ctx, path); e == nil {
				t.Error("invalid backup restored")
			}
			_, _, got, e := s.ReceiptBytes(ctx, p1)
			if e != nil || !bytes.Equal(got, orig) {
				t.Error("original changed", e)
			}
			pp, e := s.Payments(ctx)
			if e != nil {
				t.Fatal(e)
			}
			sum := int64(0)
			for _, p := range pp {
				sum += p.Amount
			}
			if sum != 7000 {
				t.Errorf("expected 7000, got %d", sum)
			}
		})
	}
}
