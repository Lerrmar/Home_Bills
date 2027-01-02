package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

func TestRKSBlockConflictsUserFacingQRAndWatchName(t *testing.T) {
	intro := "РКС-энерго\nза март 2025\nЛицевой счет: 00031\nСумма к оплате\n"
	hdr := "\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n"
	row := "12,34 12,34 01.03.2025 301,02 1,03 789,12"
	conflict := "12,34 12,34 01.03.2025 401,02 1,03 789,12"
	for _, c := range []struct {
		name, txt string
		draft     bool
	}{
		{"valid control", intro + "789,12 руб" + hdr + row, false},
		{"identical repeats", intro + "789,12 руб\n789.12 руб." + hdr + row + "\n" + row, false},
		{"repeated header conflict control", intro + "789,12 руб" + hdr + row + hdr + conflict, true},
		{"shared header conflict", intro + "789,12 руб" + hdr + row + "\n" + conflict, true},
		{"shared boxed conflict", intro + "789,12 руб\n788,12 руб" + hdr + row, true},
		{"malformed shared row", intro + "789,12 руб" + hdr + row + "\n12,34 12,34 01.03.2025 301,020 1,03 789,12", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s, e := storage.Open(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			prefix := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"
			buf := []byte(prefix + fmt.Sprintf("xref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<< /Size 2 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(prefix)))
			id, dup, e := s.ImportWatchedDocument(ctx, "synthetic.pdf", buf)
			if e != nil || dup {
				t.Fatal(e)
			}
			r := recognition.Parse(c.txt)
			raw := "ST00012|Name=РКС-энерго|PersAcc=00031|PaymPeriod=032025|Sum=78912|PersonalAcc=00000000000000000000|BIC=000000000|PayeeINN=0000000000"
			q := paymentqr.Analyze(r, "scanned", []domain.QRInput{{Page: 1, Text: raw}})
			if e = s.RecognizeAndRoute(ctx, id, r, q, "г. Примерск, ул. Тестовая, д. 42, кв. 105"); e != nil {
				t.Fatal(e)
			}
			svc := New(s)
			docs, e := svc.GetDocuments()
			if e != nil || len(docs) != 1 {
				t.Fatal("cannot read routed document", e, len(docs))
			}
			d := docs[0]
			if d.Confirmed == c.draft {
				t.Error("unsafe confirmation status")
			}
			if c.draft {
				if r.Amount != nil || r.Accrued != nil {
					t.Error("ambiguous monetary values retained")
				}
				if _, e = s.AddPayment(ctx, domain.PaymentInput{DocumentID: id, Amount: 1, PaidOn: "2025-03-31"}); !errors.Is(e, domain.ErrPaymentTarget) {
					t.Error("draft accepted as payment target", e)
				}
			} else if d.Amount == nil || *d.Amount != 78912 || d.Accrued == nil || *d.Accrued != 30205 {
				t.Error("valid confirmed values lost")
			}
			img, e := svc.PaymentQRImage(id)
			if e != nil {
				t.Fatal(e)
			}
			names, e := s.WatchedNames(ctx)
			if e != nil || len(names) != 1 {
				t.Fatal(e, len(names))
			}
			var review bool
			for _, name := range names {
				review = strings.HasPrefix(name, "На проверку")
			}
			t.Logf("PaymentQRImage returned %d base64 chars, watched review prefix=%v", len(img), review)
			if c.draft != (img == "") || c.draft != review {
				t.Error("unsafe display or rename")
			}
			if c.name == "valid control" {
				bad := recognition.Parse(intro + "789,12 руб\n788,12 руб" + hdr + row)
				qbad := paymentqr.Analyze(bad, "scanned", []domain.QRInput{{Page: 1, Text: raw}})
				if e = s.RecognizeAndRoute(ctx, id, bad, qbad, "г. Примерск, ул. Тестовая, д. 42, кв. 105"); e != nil {
					t.Fatal(e)
				}
				docs, e = svc.GetDocuments()
				if e != nil || len(docs) != 1 || !docs[0].Confirmed || docs[0].Amount == nil || *docs[0].Amount != 78912 || docs[0].Accrued == nil || *docs[0].Accrued != 30205 {
					t.Fatal("re-recognition changed confirmed monetary fields", e)
				}
			}
			preview, e := svc.PreviewDocument(id)
			if e != nil {
				t.Fatal(e)
			}
			got, e := base64.StdEncoding.DecodeString(preview)
			if e != nil || !bytes.Equal(buf, got) {
				t.Fatal("original PDF changed", e)
			}
		})
	}
}
