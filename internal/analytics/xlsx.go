package analytics

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

type cell struct {
	text   string
	number bool
	money  bool
}

func str(v string) cell { return cell{text: v} }
func num(v int) cell    { return cell{text: strconv.Itoa(v), number: true} }
func amount(v *int64) cell {
	if v == nil {
		return cell{}
	}
	return cash(*v)
}
func cash(v int64) cell {
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	return cell{text: fmt.Sprintf("%s%d.%02d", sign, v/100, v%100), number: true, money: true}
}
func esc(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' || r == 0xfffe || r == 0xffff {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func header(values ...string) []cell {
	r := []cell{}
	for _, v := range values {
		r = append(r, str(v))
	}
	return r
}
func totalsRows(gs []Group) [][]cell {
	r := [][]cell{header("Группа", "Известные начисления, руб.", "Оплачено за период, руб.", "Известно ЛС-месяцев", "Неизвестно ЛС-месяцев", "Покрытие начислений на графике, руб.", "Оплаты вне закраски, руб.")}
	for _, g := range gs {
		r = append(r, []cell{str(g.Name), amount(g.Accrued), cash(g.Paid), num(g.Known), num(g.Unknown), cash(g.CoveredPaid), cash(g.Paid - g.CoveredPaid)})
	}
	return r
}

type sheet struct {
	name string
	rows [][]cell
}

// WriteXLSX uses only inline text and literal numbers, never formulas, macros,
// external links, or raw payment requisites. Unknown sums are blank cells.
func WriteXLSX(w io.Writer, r Report) error {
	detail := [][]cell{header("Период", "Объект", "Поставщик", "Лицевой счёт", "Услуга", "Статус", "Начислено, руб.", "К оплате по PDF, руб.", "Оплачено за период, руб.")}
	for _, d := range r.Rows {
		detail = append(detail, []cell{str(d.Period), str(d.Property), str(d.Provider), str(d.Number), str(d.Service), str(d.Status), amount(d.Accrued), amount(d.Payable), cash(d.PaidFor)})
	}
	comparisons := [][]cell{header("Сравнение", "Ранее", "Позже", "Ранее, руб.", "Позже, руб.", "Разница, руб.", "Сопоставимых ЛС", "Всего ЛС")}
	for _, c := range r.Comparisons {
		old, newValue, diff := cell{}, cell{}, cell{}
		if c.Matched > 0 {
			old, newValue, diff = cash(c.Old), cash(c.New), cash(c.New-c.Old)
		}
		comparisons = append(comparisons, []cell{str(c.Label), str(c.Previous), str(c.Current), old, newValue, diff, num(c.Matched), num(c.Total)})
	}
	anomalies := [][]cell{header("Лицевой счёт", "Период", "Медиана, руб.", "Начислено, руб.", "Рост, %")}
	for _, a := range r.Anomalies {
		anomalies = append(anomalies, []cell{str(a.Account), str(a.Period), cash(a.Baseline), cash(a.Actual), {text: strconv.FormatFloat(a.Percent, 'f', 1, 64), number: true}})
	}
	info := [][]cell{header("Home Bills — локальный отчёт", "Значение"), header("Период", r.Filter.From+" — "+r.Filter.To), header("Примечание", "Начисления — подтверждённое поле начислений; неизвестные суммы пустые. Платежи относятся к расчётному периоду, дата остаётся в журнале. Покрытие графика ограничено положительным начислением каждого ЛС/периода; остаток оплаты вне закраски не означает переплату у поставщика."), {str("Непривязанные PDF в архиве (все объекты)"), num(r.Unassigned)}, header("Покрытие", "Исторические ЛС по наблюдаемому диапазону; действующие ЛС включены в последний месяц. Не подтверждение поставщика."), header("Аномалии", "Рост ≥30% и ≥300 рублей против медианы 3–6 предыдущих непрерывных известных месяцев."), header("Оценка", "Медиана 3–6 непрерывных известных месяцев по действующим ЛС, не прогноз долга."), {str("Прогноз начислений " + r.Forecast.Period), amount(r.Forecast.Amount)}, {str("ЛС в прогнозе"), num(r.Forecast.Covered), num(r.Forecast.Total)}}
	sheets := []sheet{{"О отчёте", info}, {"Месяцы", totalsRows(r.Months)}, {"Объекты", totalsRows(r.Properties)}, {"Поставщики", totalsRows(r.Providers)}, {"Услуги", totalsRows(r.Services)}, {"Детализация", detail}, {"Сравнение", comparisons}, {"Необычные начисления", anomalies}, {"Годы (выбранный период)", totalsRows(r.Years)}}
	z := zip.NewWriter(w)
	write := func(name, content string) error {
		f, e := z.Create(name)
		if e != nil {
			return e
		}
		_, e = io.WriteString(f, content)
		return e
	}
	const decl = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	var types, work, rels strings.Builder
	types.WriteString(decl + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	work.WriteString(decl + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	rels.WriteString(decl + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="styles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	for i, s := range sheets {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&work, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(s.name), n, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		f, e := z.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", n))
		if e != nil {
			return e
		}
		if _, e = io.WriteString(f, decl+`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetFormatPr defaultRowHeight="16"/><cols><col min="1" max="1" width="31" customWidth="1"/><col min="2" max="10" width="25" customWidth="1"/></cols><sheetData>`); e != nil {
			return e
		}
		for j, row := range s.rows {
			var b strings.Builder
			fmt.Fprintf(&b, `<row r="%d">`, j+1)
			for k, c := range row {
				if c.text == "" && !c.number {
					continue
				}
				ref := fmt.Sprintf("%c%d", 'A'+k, j+1)
				if c.number {
					style := ""
					if c.money {
						style = ` s="1"`
					}
					fmt.Fprintf(&b, `<c r="%s"%s><v>%s</v></c>`, ref, style, c.text)
				} else {
					fmt.Fprintf(&b, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, esc(c.text))
				}
			}
			b.WriteString("</row>")
			if _, e = io.WriteString(f, b.String()); e != nil {
				return e
			}
		}
		if _, e = io.WriteString(f, "</sheetData></worksheet>"); e != nil {
			return e
		}
	}
	types.WriteString("</Types>")
	work.WriteString("</sheets></workbook>")
	rels.WriteString("</Relationships>")
	for _, v := range [][2]string{{"[Content_Types].xml", types.String()}, {"xl/workbook.xml", work.String()}, {"xl/_rels/workbook.xml.rels", rels.String()}, {"_rels/.rels", decl + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`}, {"xl/styles.xml", decl + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="4" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`}} {
		if e := write(v[0], v[1]); e != nil {
			return e
		}
	}
	return z.Close()
}
