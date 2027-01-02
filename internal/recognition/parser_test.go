package recognition

import (
	"strings"
	"testing"
)

func TestSupportedLayouts(t *testing.T) {
	cases := []struct {
		code, text, account string
		amount, accrued     int64
	}{
		{"residentid", "ООО УК БИЗНЕС СИТИ ДОМ\nЛ/с 000123\nНачислено за Ноябрь 2026 123,45\nВсего к оплате 456р 78к", "000123", 45678, 12345},
		{"epd47", "АО ЕИРЦ ЛО\nСЧЁТ НА ОПЛАТУ ПО ЛС 000234 Ноябрь 2026\nНачислено за период: 123,45 руб.\nИтого к оплате за ЖКУ: 456,78 руб.\nСтрахование 99,00", "000234", 45678, 12345},
		{"rtk", "Единый платежный документ за ноябрь 2026г.\nТЕПЛОСЕТЕВАЯ КОМПАНИЯ\nЛицевой счет: 000345\nНачислено в текущем периоде: 123,45 р.\nВсего к оплате: 1 456,78 р.", "000345", 145678, 12345},
		{"rks", "ООО РКС-энерго\nза ноябрь 2026г.\nЛицевой счет: 000456\nСумма к оплате\nстрока\n456,78 руб\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.11.2026 123,45 0,00 456,78", "000456", 45678, 12345},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			r := Parse(c.text)
			if r.Status != "recognized" || r.Provider != c.code || r.Account != c.account || r.Period != "2026-11" || r.Amount == nil || *r.Amount != c.amount || r.Accrued == nil || *r.Accrued != c.accrued {
				t.Fatalf("unexpected %+v", r)
			}
		})
	}
}
func TestUnknownConflictAndZero(t *testing.T) {
	if r := Parse("неизвестный документ 123,45"); r.Status != "manual" || r.Amount != nil {
		t.Fatal(r)
	}
	base := "ТЕПЛОСЕТЕВАЯ КОМПАНИЯ\nЕдиный платежный документ за ноябрь 2026\nЛицевой счет: 0001\nВсего к оплате: 0,00"
	if r := Parse(base); r.Amount == nil || *r.Amount != 0 {
		t.Fatal(r)
	}
	if r := Parse(base + "\nВсего к оплате: 1,00"); r.Amount != nil || r.Status != "partial" {
		t.Fatal(r)
	}
	if r := Parse(base + "\nЛицевой счет: 0002"); r.Account != "" || r.Status != "partial" {
		t.Fatal(r)
	}
}

func TestResidentZeroAndSignedAccrual(t *testing.T) {
	// Synthetic amounts, structure from the supported layout only.
	for _, c := range []struct {
		name, rows   string
		due, accrued int64
	}{
		{"negative correction", "Начислено за Январь 2026 -125,50\nВсего к оплате -", 0, -12550},
		{"covered by credit", "Начислено за Февраль 2026 80,20\nПереплата на 28.02.2026: 125р 50к\nВсего к оплате -", 0, 8020},
		{"partial credit", "Начислено за Март 2026 90,10\nПереплата на 31.03.2026: 45р 30к\nВсего к оплате 44р 80к", 4480, 9010},
		{"normal", "Начислено за Июнь 2026 91,00\nВсего к оплате 91р 00к", 9100, 9100},
		{"unicode correction", "Начислено за Сентябрь 2026 −30,10\nВсего к оплате —", 0, -3010},
		{"explicit zero", "Начислено за Октябрь 2026 0,00\nВсего к оплате 0р 00к", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := Parse("Resident ID\nЛ/с 00099\n" + c.rows)
			if r.Status != "recognized" || r.Amount == nil || *r.Amount != c.due || r.Accrued == nil || *r.Accrued != c.accrued {
				t.Fatalf("%+v", r)
			}
		})
	}
}
func TestResidentDashDoesNotInventZero(t *testing.T) {
	base := "Resident ID\nЛ/с 00099\n"
	for _, text := range []string{
		"Начислено за Январь 2026 100,00\nВсего к оплате -",
		"Начислено за Январь 2026 100,00\nПереплата на 31.12.2025: 120р 00к\nВсего к оплате -",
		"Начислено за Январь 2026 100,00\nПереплата на 31.01.2026: 99р 99к\nВсего к оплате -",
		"Начислено за Январь 2026 100,00\nПереплата на 31.01.2026: 100р 00к\nПереплата на 31.01.2026: 1р 00к\nВсего к оплате -",
		"Начислено за Январь 2026 -1,00\nВсего к оплате",
		"Начислено за Январь 2026 -1,00\nВсего к оплате -\nВсего к оплате 5р 00к",
		"Начислено за Январь 2026 -1,00\nВсего к оплате - неизвестно",
		"Начислено за Январь 2026 -1,00",
	} {
		r := Parse(base + text)
		if r.Amount != nil || r.Status == "recognized" {
			t.Fatalf("invented amount for %q", text)
		}
	}
}

func TestMalformedPrintedValuesRemainUnknown(t *testing.T) {
	for _, body := range []string{
		"Начислено за период: 12,345 руб.\nИтого к оплате за ЖКУ: 10,00 руб.",
		"Начислено за период: 12,34 руб.\nИтого к оплате за ЖКУ: 10,00 руб.\nИтого к оплате за ЖКУ: 10,001 руб.",
		"Начислено за период: 12,34 руб.\nНачислено за период: 12,345 руб.\nИтого к оплате за ЖКУ: 10,00 руб.",
		"Начислено за период: 12,34 руб.\nИтого к оплате за ЖКУ: 1,000.00 руб.",
		"Начислено за период: 12,34 руб.\nИтого к оплате за ЖКУ: 10,00 руб.\nИтого к оплате за ЖКУ: 11,00 руб.",
	} {
		r := Parse("АО ЕИРЦ ЛО\nСЧЁТ НА ОПЛАТУ ПО ЛС 000234 Ноябрь 2026\n" + body)
		if r.Amount != nil || r.Status == "recognized" {
			t.Fatal("ambiguous full field accepted", body, r)
		}
	}
}

func TestLatePrintedTotals(t *testing.T) {
	gap := strings.Repeat("\nСлужебная строка", 60)
	for _, c := range []struct{ name, base, same, bad, malformed string }{
		{"Resident", "Resident ID\nЛ/с 00001\nНачислено за Ноябрь 2026 123,45\nВсего к оплате 456р 78к", "Начислено за Ноябрь 2026 123,45\nВсего к оплате 456р 78к", "Всего к оплате 457р 78к", "Начислено за Ноябрь 2026 123,4"},
		{"EPD", "АО ЕИРЦ ЛО\nСЧЁТ НА ОПЛАТУ ПО ЛС 00001 Ноябрь 2026\nНачислено за период: 123,45 руб.\nИтого к оплате за ЖКУ: 456,78 руб.", "Начислено за период: 123,45 руб.\nИтого к оплате за ЖКУ: 456,78 руб.", "Начислено за период: 124,45 руб.", "Итого к оплате за ЖКУ: неизвестно"},
		{"RKS", "ООО РКС-энерго\nза ноябрь 2026г.\nЛицевой счет: 00001\nСумма к оплате\n456,78 руб\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.11.2026 123,45 0,00 456,78", "Сумма к оплате\n456,78 руб\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.11.2026 123,45 0,00 456,78", "Сумма к оплате\n999,00 руб", "Дата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\nнеизвестно"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if r := Parse(c.base + gap + "\n" + c.same); r.Amount == nil || *r.Amount != 45678 || r.Accrued == nil || *r.Accrued != 12345 || r.Status != "recognized" {
				t.Fatalf("identical repeat rejected: %+v", r)
			}
			for _, tail := range []string{c.bad, c.malformed} {
				if r := Parse(c.base + gap + "\n" + tail); r.Amount != nil || r.Status == "recognized" {
					t.Fatalf("ambiguous late money accepted: %+v", r)
				}
			}
		})
	}
}
