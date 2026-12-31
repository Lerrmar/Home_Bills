package paymentqr

import (
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"testing"
)

func TestFormatsAndExactValues(t *testing.T) {
	for _, p := range []string{"112026", "11.2026", "11/2026", "11-2026"} {
		c := Parse(domain.QRInput{Page: 1, Text: "ST00012|Name=УК Бизнес Сити Дом (тест)|Personalacc=00000000000000000000|PayeeINN=0000000000|persAcc=000123|paymPeriod=" + p + "|Sum=0|AddAmount=100|SumСтраховка=200|Purpose=Тест=данные"})
		if c.Format != "ST00012" || c.Account != "000123" || c.Period != "2026-11" || c.Amount == nil || *c.Amount != 0 || c.Provider != "residentid" || len(c.Issues) != 0 || c.Fields["sumстраховка"] != "200" || c.Fields["purpose"] != "Тест=данные" {
			t.Fatal("failed to parse synthetic fields")
		}
	}
}
func TestMalformedAndConflict(t *testing.T) {
	for _, s := range []string{"ST00012|Sum=1.00", "ST00012|Sum=-1", "ST00012|Sum=999999999999999999999", "ST00012|Sum=not a number"} {
		c := Parse(domain.QRInput{Page: 1, Text: s})
		if c.Amount != nil || len(c.Issues) == 0 {
			t.Fatal("accepted invalid sum")
		}
	}
	c := Parse(domain.QRInput{Page: 1, Text: "ST00012|PersAcc=001|persacc=002|PaymPeriod=132026|Sum=100"})
	if len(c.Issues) < 2 {
		t.Fatal("missing warnings")
	}
	v := int64(100)
	text := domain.Recognition{Provider: "rtk", Account: "001", Period: "2026-11", Amount: &v}
	qr := domain.QRInput{Page: 1, Text: "ST00012|Name=РКС-энерго тест|PersAcc=002|PaymPeriod=122026|Sum=101"}
	a := Analyze(text, "scanned", []domain.QRInput{qr})
	if len(a.Warnings) != 4 || a.Suggestion.Account != "001" || *a.Suggestion.Amount != 100 {
		t.Fatal("conflict overwrote text or not detected")
	}
}
func TestFallbackAndAlternatives(t *testing.T) {
	q := domain.QRInput{Page: 1, Text: "ST00012|Name=РКС-энерго тест|PersAcc=0001|PaymPeriod=112026|Sum=0|AddAmount=999"}
	url := domain.QRInput{Page: 1, Text: "https://example.invalid/pay"}
	a := Analyze(domain.Recognition{Status: "manual"}, "scanned", []domain.QRInput{q, q, url})
	if a.Status != "found" || len(a.Codes) != 2 || len(a.Warnings) != 0 || a.Suggestion.Status != "recognized" || a.Suggestion.Amount == nil || *a.Suggestion.Amount != 0 || a.Suggestion.Accrued != nil {
		t.Fatal("unexpected fallback")
	}
	q2 := q
	q2.Text += "|Purpose=Второй вариант"
	b := Analyze(domain.Recognition{Status: "manual"}, "scanned", []domain.QRInput{q, q2})
	if len(b.Warnings) == 0 || b.Suggestion.Amount != nil {
		t.Fatal("ambiguous QR selected")
	}
	if c := Analyze(domain.Recognition{}, "scanned", nil); c.Status != "not_found" {
		t.Fatal("missing not-found")
	}
	if c := Analyze(domain.Recognition{}, "partial", []domain.QRInput{q}); c.Suggestion.Amount != nil {
		t.Fatal("partial scan selected QR")
	}
}
