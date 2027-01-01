package recognition

import "testing"

func TestMeterTables(t *testing.T) {
	text := "Информация об индивидуальном приборе учета (ИПУ) электрической энергии:\nЭлектроэнергия (Ночная) 000000000001 01.01.2030 1 000,00 01.01.2026 1 015,00 01.02.2026 1 15,00\nИнформация об общедомовом потреблении:\nЭлектроэнергия (Дневная) 000000000002 01.01.2030 1 000,00 01.01.2026 1 200,00 01.02.2026 1 200,00"
	a := ParseMeters(text)
	if len(a) != 1 || a[0].Usage != "15.00" || a[0].Previous != "1000.00" || a[0].CurrentDate != "2026-02-01" {
		t.Fatal(a)
	}
	a = ParseMeters("ИПУ Предыдущее\nГВС 00000000001 01.01.2030 по счетчику 01.02.2026 0\nСуммарный объем")
	if len(a) != 1 || a[0].Previous != "0" || a[0].Current != "" || a[0].Usage != "" || a[0].Unit != "" {
		t.Fatal(a)
	}
	a = ParseMeters("Приборы учета\nХолодное\n00000000001 водоснабжение\n01. 01.2030 12. 345\nРАСШИФРОВКА СЧЁТА")
	if len(a) != 1 || a[0].Previous != "12.345" || a[0].Current != "" || a[0].PreviousDate != "" {
		t.Fatal(a)
	}
	a = ParseMeters("Приборы учета\nХолодное\n00000000001 01. 01.2030 12. 345\nводоснабжение\nРАСШИФРОВКА СЧЁТА")
	if len(a) != 1 || a[0].Previous != "12.345" || a[0].Current != "" {
		t.Fatal(a)
	}
	if a = ParseMeters("ПОКАЗАНИЯ ПО ОДПУ\nХВС 123 456\nОтопление 0,001"); len(a) != 0 {
		t.Fatal(a)
	}
}

func TestCommonHouseSectionCannotReenableIndividualParser(t *testing.T) {
	row := "Отопление 00000000001 01.01.2030 по счетчику 01.02.2026 123"
	water := "Приборы учета\nХолодное\n00000000001 водоснабжение\n01. 01.2030 12. 345"
	for _, title := range []string{"Общедомовой прибор учета (ОДПУ)", "Коллективный прибор учёта", "Показания по ОДПУ"} {
		if a := ParseMeters(title + "\nПо типу прибора\nПредыдущее показание\n" + row + "\n" + water); len(a) != 0 {
			t.Fatal(title, a)
		}
		if a := ParseMeters(title + "\nПредыдущее\n" + row + "\nИПУ Предыдущее\n" + row); len(a) != 1 || a[0].Previous != "123" {
			t.Fatal(a)
		}
	}
}

func TestMetersRejectNegatedIndividualAndGenericHeading(t *testing.T) {
	row := "Отопление 00000000001 01.01.2030 по счетчику 01.02.2026 123"
	for _, title := range []string{"ИПУ отсутствует", "Индивидуальный прибор учета не установлен", "Информация об индивидуальном приборе учета отсутствует", "По типу прибора", "Предыдущее показание"} {
		for _, prefix := range []string{"", "Общедомовой прибор учета (ОДПУ)\n"} {
			if got := ParseMeters(prefix + title + "\nПредыдущее показание\n" + row); len(got) != 0 {
				t.Fatal(title, got)
			}
		}
	}
	if got := ParseMeters("ОДПУ\nИПУ отсутствует\nПредыдущее показание\n" + row + "\nПоказания по ИПУ\nПредыдущее показание\n" + row); len(got) != 1 || got[0].Previous != "123" {
		t.Fatal(got)
	}
}
