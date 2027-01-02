package recognition

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

const rksSyntheticIntro = "РКС-энерго\nза март 2025\nЛицевой счет: 00031\nСумма к оплате\n"
const rksSyntheticDetail = "\nДата последней оплаты Сумма к оплате, руб\nэл.энергия Пени,%\n"
const rksSyntheticRow = "12,34 12,34 01.03.2025 301,02 1,03 789,12"

func assertRKSDraft(t *testing.T, text string) {
	t.Helper()
	r := Parse(text)
	if r.Provider != "rks" || r.Status != "partial" || r.Amount != nil || r.Accrued != nil {
		t.Fatalf("ambiguous RKS totals accepted: provider=%q status=%q amount=%v accrued=%v", r.Provider, r.Status, r.Amount, r.Accrued)
	}
}

func assertRKSRecognized(t *testing.T, text string, due, accrued int64) {
	t.Helper()
	r := Parse(text)
	if r.Provider != "rks" || r.Status != "recognized" || r.Account != "00031" || r.Period != "2025-03" || r.Amount == nil || *r.Amount != due || r.Accrued == nil || *r.Accrued != accrued {
		t.Fatalf("supported RKS layout rejected or changed: %+v; expected %d/%d", r, due, accrued)
	}
}

func TestRKSWithinBlockConflicts(t *testing.T) {
	for _, tc := range []struct{ name, box, rows string }{
		{"different boxed totals", "789,12 руб\n788,12 руб", rksSyntheticRow},
		{"different accrued rows", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 401,02 1,03 789,12"},
		{"different penalties", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 301,02 1,04 789,12"},
		{"equal accrued sum but different component amounts", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 302,02 0,03 789,12"},
		{"different detailed total", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 301,02 1,03 788,12"},
		{"malformed boxed repeat", "789,12 руб\n789,123 руб", rksSyntheticRow},
		{"boxed repeat with invalid suffix", "789,12 руб\n789,12 руб. лишнее", rksSyntheticRow},
		{"malformed boxed before valid", "789,123 руб\n789,12 руб", rksSyntheticRow},
		{"malformed detailed repeat", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 301,020 1,03 789,12"},
		{"malformed detailed repeat without leading columns", "789,12 руб", "01.03.2025 301,02 1,03 789,12\n01.03.2025 301,020 1,03 789,12"},
		{"boxed OCR placeholder", "789,12 руб\n789,?2 руб", rksSyntheticRow},
		{"boxed fully obscured value", "789,12 руб\n*** руб", rksSyntheticRow},
		{"damaged leading detail column", "789,12 руб", rksSyntheticRow + "\n12,3? 12,34 01.03.2025 401,020 1,03 789,12"},
		{"damaged detail date", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.20?5 401,020 1,03 789,12"},
		{"overflow boxed repeat", "789,12 руб\n999999999999999999999999,99 руб", rksSyntheticRow},
		{"overflow detailed repeat", "789,12 руб", rksSyntheticRow + "\n12,34 12,34 01.03.2025 999999999999999999999999,99 1,03 789,12"},
		{"conflicting detailed row after blank separators", "789,12 руб", rksSyntheticRow + "\n\n12,34 12,34 01.03.2025 401,02 1,03 789,12"},
	} {
		t.Run(tc.name, func(t *testing.T) { assertRKSDraft(t, rksSyntheticIntro+tc.box+rksSyntheticDetail+tc.rows) })
	}
}

func TestRKSBlockBoundariesAndControls(t *testing.T) {
	base := rksSyntheticIntro + "789,12 руб" + rksSyntheticDetail + rksSyntheticRow
	for _, tc := range []struct{ name, text string }{
		{"single", base},
		{"valid detail without leading columns", rksSyntheticIntro + "789,12 руб" + rksSyntheticDetail + "01.03.2025 301,02 1,03 789,12\n01.03.2025 301,02 1,03 789,12"},
		{"identical adjacent boxed and detail rows", rksSyntheticIntro + "789,12 руб\n789.12 руб." + rksSyntheticDetail + rksSyntheticRow + "\n" + rksSyntheticRow},
		{"irrelevant labelled table numbers", base + "\nРасход электроэнергии\nПоказания 789,99 123,45\nТариф 5,00 руб"},
		{"numeric-only table columns outside exact layout", base + "\nРасчёт расхода\n12,34 13,45 678,91"},
		{"row-like numbers after explicit unrelated label", base + "\nРасчёт расхода\n12,34 12,34 01.03.2025 401,02 1,03 789,12"},
		{"identical detail after blank separators", base + "\n\n" + rksSyntheticRow},
		{"unrelated decimal amounts outside boxed eight lines", rksSyntheticIntro + "789,12 руб\n" + strings.Repeat("Служебное примечание\n", 7) + "999,99 руб" + rksSyntheticDetail + rksSyntheticRow},
		{"boxed boundary eight lines", rksSyntheticIntro + strings.Repeat("Служебное примечание\n", 7) + "789,12 руб" + rksSyntheticDetail + rksSyntheticRow},
		{"repeated headings separated by unrelated fields", base + strings.Repeat("\nСлужебное примечание", 60) + "\nСумма к оплате\n789,12 руб" + rksSyntheticDetail + rksSyntheticRow},
	} {
		t.Run(tc.name, func(t *testing.T) { assertRKSRecognized(t, tc.text, 78912, 30205) })
	}
	t.Run("signed accrual and zero due", func(t *testing.T) {
		assertRKSRecognized(t, rksSyntheticIntro+"0,00 руб\n0.00 руб."+rksSyntheticDetail+"12,34 12,34 01.03.2025 -23,45 0,00 0,00\n12,34 12,34 01.03.2025 -23,45 0,00 0,00", 0, -2345)
	})
	t.Run("boxed outside supported boundary", func(t *testing.T) {
		assertRKSDraft(t, rksSyntheticIntro+strings.Repeat("Служебное примечание\n", 8)+"789,12 руб"+rksSyntheticDetail+rksSyntheticRow)
	})
	t.Run("combined accrual overflow", func(t *testing.T) {
		assertRKSDraft(t, rksSyntheticIntro+"789,12 руб"+rksSyntheticDetail+"12,34 12,34 01.03.2025 "+rksMoney(domain.MaxAmount)+" 0,01 789,12")
	})
}

func rksMoney(v int64) string {
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d,%02d", sign, v/100, v%100)
}

// Deterministic generation covers all positions and independent changes of
// each monetary component. The value/test oracle is derived from integers,
// not from the parser's regex or implementation.
func TestRKSGeneratedMonetaryRepetitions(t *testing.T) {
	const due int64 = 78912
	for _, accr := range []int64{-12345, 0, 1, 30102, 1234567} {
		for _, pen := range []int64{0, 1, 103} {
			for count := 2; count <= 4; count++ {
				name := fmt.Sprintf("%d_%d_%d", accr, pen, count)
				t.Run(name, func(t *testing.T) {
					row := func(a, p, d int64) string {
						return "12,34 12,34 01.03.2025 " + rksMoney(a) + " " + rksMoney(p) + " " + rksMoney(d)
					}
					box := strings.Repeat(rksMoney(due)+" руб\n", count)
					rows := strings.Repeat(row(accr, pen, due)+"\n", count)
					assertRKSRecognized(t, rksSyntheticIntro+strings.TrimSuffix(box, "\n")+rksSyntheticDetail+strings.TrimSuffix(rows, "\n"), due, accr+pen)
					for pos := 0; pos < count; pos++ {
						boxes := strings.Split(strings.TrimSuffix(box, "\n"), "\n")
						boxes[pos] = rksMoney(due+1) + " руб"
						assertRKSDraft(t, rksSyntheticIntro+strings.Join(boxes, "\n")+rksSyntheticDetail+strings.TrimSuffix(rows, "\n"))
						for _, change := range [][3]int64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, -1, 0}} {
							detailRows := strings.Split(strings.TrimSuffix(rows, "\n"), "\n")
							detailRows[pos] = row(accr+change[0], pen+change[1], due+change[2])
							assertRKSDraft(t, rksSyntheticIntro+strings.TrimSuffix(box, "\n")+rksSyntheticDetail+strings.Join(detailRows, "\n"))
						}
					}
				})
			}
		}
	}
}
