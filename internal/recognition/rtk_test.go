package recognition

import (
	"strings"
	"testing"
)

const rtkSynthetic = "123456, г. Примерск, ул. Тестовая, д. 9, кв. 8Н\nЕдиный платежный документ за декабрь 2022г.\nООО Региональная Теплосетевая Компания\nЗадолженность на начало периода: 0,00 р.\nНачислено в текущем периоде: -12,34 р.\nОплачено в текущем периоде: 0,00 р.\nАванс на конец периода 12,34 р.\nВсего к оплате: 0,00 р.\nАдрес: г. Другой, ул. Юридическая, д. 5\nСведения о плательщике Справочная информация\nЛицевой счет: 0000001234 Услуга\nАдрес: г. Примерск, ул. Тестовая, д. 9, кв.8Н\nПлательщики: Синтетический\nИнформация о начислениях"

func TestRTKZeroEvidence(t *testing.T) {
	for _, c := range []struct {
		name, text string
		accrued    int64
	}{
		{"correction", rtkSynthetic, -1234},
		{"zero", strings.ReplaceAll(strings.ReplaceAll(rtkSynthetic, "-12,34", "0,00"), "Аванс на конец периода 12,34 р.\n", ""), 0},
		{"credit", strings.ReplaceAll(strings.ReplaceAll(rtkSynthetic, "Задолженность на начало периода: 0,00", "Аванс на начало периода: 20,00"), "-12,34", "7,66"), 766},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := Parse(c.text)
			if !r.ZeroBalanceVerified || r.Amount == nil || *r.Amount != 0 || r.Accrued == nil || *r.Accrued != c.accrued || r.Period != "2022-12" || PremisesAddress(c.text, "rtk") == "" {
				t.Fatalf("%+v", r)
			}
		})
	}
}
func TestRTKZeroRejectsAmbiguity(t *testing.T) {
	for _, c := range []string{
		strings.ReplaceAll(rtkSynthetic, "Всего к оплате: 0,00", "Всего к оплате: 0,001"),
		strings.ReplaceAll(rtkSynthetic, "Аванс на конец периода 12,34", "Аванс на конец периода 12,33"),
		strings.ReplaceAll(rtkSynthetic, "Аванс на конец периода 12,34 р.\n", ""),
		strings.ReplaceAll(rtkSynthetic, "Оплачено в текущем периоде: 0,00 р.\n", ""),
		strings.ReplaceAll(rtkSynthetic, "кв.8Н", "кв.9Н"),
		rtkSynthetic + "\nЛицевой счет: 0000001235",
		rtkSynthetic + "\nЛицевой счет: 0000001234X",
		rtkSynthetic + "\nЕдиный платежный документ за январь 2023г.",
		rtkSynthetic + strings.Repeat("\nСтрока", 60) + "\nВсего к оплате: 100,00 р.",
		rtkSynthetic + "\nНачислено в текущем периоде: неизвестно",
		strings.ReplaceAll(rtkSynthetic, "-12,34", "12,34"),
	} {
		if r := Parse(c); r.ZeroBalanceVerified {
			t.Fatalf("false verified: %+v", r)
		}
	}
}
func TestOlderRublesAndPenalty(t *testing.T) {
	r := Parse("ООО БИЗНЕС СИТИ ДОМ\nЛ/с 0005\nНачислено за Декабрь 2019 123,45\nВсего к оплате 1 234р 56к\nОплатить до 10.01.2020")
	if r.Period != "2019-12" || r.Amount == nil || *r.Amount != 123456 || r.Accrued == nil || *r.Accrued != 12345 {
		t.Fatal(r)
	}
	r = Parse("ООО РКС-энерго\nза январь 2020г.\nЛицевой счет: 000456\nСумма к оплате\nстрока\n456,78 руб\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n12,34 12,34 01.01.2020 123,45 1,23 456,78")
	if r.Accrued == nil || *r.Accrued != 12468 || r.Amount == nil || *r.Amount != 45678 {
		t.Fatal(r)
	}
}
