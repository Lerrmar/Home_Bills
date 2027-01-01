package storage

import (
	"context"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/paymentqr"
	"github.com/Lerrmar/Home_Bills/internal/recognition"
	"strings"
	"testing"
)

func TestRTKZeroRetryAndReview(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	text := "123456, г. Примерск, ул. Тестовая, д. 9, кв. 8Н\nЕдиный платежный документ за декабрь 2022г.\nООО Региональная Теплосетевая Компания\nЗадолженность на начало периода: 0,00 р.\nНачислено в текущем периоде: -12,34 р.\nОплачено в текущем периоде: 0,00 р.\nАванс на конец периода 12,34 р.\nВсего к оплате: 0,00 р.\nСведения о плательщике\nЛицевой счет: 0000001234\nАдрес: г. Примерск, ул. Тестовая, д. 9, кв.8Н\nПлательщики: Синтетический"
	r := recognition.Parse(text)
	address := recognition.PremisesAddress(text, "rtk")
	id, _, e := s.ImportWatchedDocument(ctx, "synthetic.pdf", demoPDF("zero retry"))
	if e != nil {
		t.Fatal(e)
	}
	old := r
	old.ZeroBalanceVerified = false
	if e = s.RecognizeAndRoute(ctx, id, old, paymentqr.Analyze(old, "scanned", nil), ""); e != nil {
		t.Fatal(e)
	}
	docs, _ := s.Documents(ctx)
	if docs[0].Confirmed {
		t.Fatal("old draft confirmed")
	}
	names, e := s.WatchedNames(ctx)
	if e != nil || !strings.HasPrefix(names[docs[0].SHA256], "На проверку") {
		t.Fatal("draft naming not preserved", e)
	}
	if e = s.RetryDraftRouting(ctx, id, r, paymentqr.Analyze(r, "scanned", nil), address); e != nil {
		t.Fatal(e)
	}
	docs, _ = s.Documents(ctx)
	d := docs[0]
	if !d.Confirmed || d.ConfirmationSource != "automatic_zero" || d.Amount == nil || *d.Amount != 0 || d.Accrued == nil || *d.Accrued != -1234 {
		t.Fatalf("%+v", d)
	}
	names, e = s.WatchedNames(ctx)
	if e != nil || !strings.HasPrefix(names[d.SHA256], "12.2022 — ") {
		t.Fatal("confirmed watched name", e)
	}
	// QR present, conflicting balances, partial scan stay in review; no payments created.
	for i, c := range []struct {
		text, status string
		codes        []domain.QRInput
	}{
		{text, "partial", nil},
		{strings.ReplaceAll(text, "12,34 р.\nВсего", "12,33 р.\nВсего"), "scanned", nil},
		{text, "scanned", []domain.QRInput{{Page: 1, Text: "https://example.invalid"}}},
	} {
		r := recognition.Parse(c.text)
		id, _, e := s.ImportDocument(ctx, "draft.pdf", demoPDF(string(rune('a'+i))))
		if e != nil {
			t.Fatal(e)
		}
		if e = s.RecognizeAndRoute(ctx, id, r, paymentqr.Analyze(r, c.status, c.codes), address); e != nil {
			t.Fatal(e)
		}
		docs, _ = s.Documents(ctx)
		if docs[0].Confirmed {
			t.Fatal("ambiguous draft confirmed")
		}
	}
	payments, e := s.Payments(ctx)
	if e != nil || len(payments) != 0 {
		t.Fatal("unexpected payment", e)
	}
}
