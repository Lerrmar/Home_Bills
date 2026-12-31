package recognition

import "testing"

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
