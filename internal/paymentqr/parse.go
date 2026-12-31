package paymentqr

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Lerrmar/Home_Bills/internal/domain"
)

var fieldKey = regexp.MustCompile(`^[\pL][\pL\pN_]{0,63}$`)
var digits = regexp.MustCompile(`^[0-9]+$`)
var periodPattern = regexp.MustCompile(`^(0[1-9]|1[0-2])[./-]?([0-9]{4})$`)

func period(s string) string {
	m := periodPattern.FindStringSubmatch(s)
	if m == nil || m[2] == "0000" {
		return ""
	}
	return m[2] + "-" + m[1]
}
func provider(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "бизнес сити дом") || strings.Contains(n, "resident id"):
		return "residentid"
	case strings.Contains(n, "еирц ло") || strings.Contains(n, "единый информационно-расчетный центр ленинградской области"):
		return "epd47"
	case strings.Contains(n, "региональная теплосетевая компания"):
		return "rtk"
	case strings.Contains(n, "ркс-энерго") || strings.Contains(n, "ркс энерго"):
		return "rks"
	}
	return ""
}
func Parse(input domain.QRInput) domain.PaymentQR {
	c := domain.PaymentQR{Page: input.Page, Format: "unknown", Fields: map[string]string{}, Issues: []string{}}
	s := strings.TrimSpace(input.Text)
	if len(s) > MaxPayload || !utf8.ValidString(s) {
		c.Issues = append(c.Issues, "Некорректная длина или кодировка QR")
		return c
	}
	if strings.HasPrefix(strings.ToLower(s), "https://") || strings.HasPrefix(strings.ToLower(s), "http://") {
		c.Format = "url"
		c.Raw = s
		return c
	}
	if !strings.HasPrefix(s, "ST00012|") {
		c.Raw = s
		return c
	}
	c.Format = "ST00012"
	c.Raw = input.Text
	for _, part := range strings.Split(s, "|")[1:] {
		k, v, ok := strings.Cut(part, "=")
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !ok || !fieldKey.MatchString(k) || len(v) > 4096 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			c.Issues = append(c.Issues, "Некорректное поле QR")
			continue
		}
		if old, ok := c.Fields[k]; ok && old != v {
			c.Issues = append(c.Issues, "Противоречивое повторное поле "+k)
			continue
		}
		c.Fields[k] = v
	}
	c.Provider = provider(c.Fields["name"])
	c.Account = c.Fields["persacc"]
	if c.Account != "" && (!digits.MatchString(c.Account) || len(c.Account) > 64) {
		c.Account = ""
		c.Issues = append(c.Issues, "Неизвестный формат лицевого счёта QR")
	}
	c.Period = period(c.Fields["paymperiod"])
	if c.Fields["paymperiod"] != "" && c.Period == "" {
		c.Issues = append(c.Issues, "Неизвестный формат месяца QR")
	}
	if s, ok := c.Fields["sum"]; ok {
		x, e := strconv.ParseInt(s, 10, 64)
		if e == nil && digits.MatchString(s) && x <= domain.MaxAmount {
			c.Amount = &x
		} else {
			c.Issues = append(c.Issues, "Некорректная сумма QR")
		}
	}
	for k, n := range map[string]int{"personalacc": 20, "correspacc": 20, "bic": 9, "kpp": 9} {
		if v := c.Fields[k]; v != "" && (len(v) != n || !digits.MatchString(v)) {
			c.Issues = append(c.Issues, "Некорректный формат "+k)
		}
	}
	if v := c.Fields["payeeinn"]; v != "" && ((len(v) != 10 && len(v) != 12) || !digits.MatchString(v)) {
		c.Issues = append(c.Issues, "Некорректный формат ИНН")
	}
	return c
}

// Analyze compares independent text extraction and each decoded payment QR.
// QR-only suggestions never overwrite confirmed data or infer monthly accrual.
func Analyze(text domain.Recognition, status string, inputs []domain.QRInput) domain.QRAnalysis {
	a := domain.QRAnalysis{Status: status, Codes: []domain.PaymentQR{}, Warnings: []string{}, Suggestion: text}
	seen := map[string]bool{}
	payments := []domain.PaymentQR{}
	for _, in := range inputs {
		if len(a.Codes) >= MaxCodes {
			a.Status = "partial"
			break
		}
		if in.Page < 1 || in.Page > 3 || len(in.Text) > MaxPayload || in.Text == "" {
			a.Status = "partial"
			continue
		}
		key := fmt.Sprintf("%d:%s", in.Page, in.Text)
		if seen[key] {
			continue
		}
		seen[key] = true
		c := Parse(in)
		a.Codes = append(a.Codes, c)
		if c.Format == "ST00012" {
			payments = append(payments, c)
		}
	}
	if len(a.Codes) > 0 && a.Status == "scanned" {
		a.Status = "found"
	}
	if len(a.Codes) == 0 && a.Status == "scanned" {
		a.Status = "not_found"
	}
	if len(payments) > 1 {
		a.Warnings = append(a.Warnings, "Найдено несколько платёжных QR: выберите реквизиты вручную")
	}
	if len(payments) == 0 {
		return a
	}
	for i, c := range payments {
		prefix := fmt.Sprintf("Платёжный QR %d: ", i+1)
		for _, issue := range c.Issues {
			a.Warnings = append(a.Warnings, prefix+issue)
		}
		compare := func(label, x, y string) {
			if x != "" && y != "" && x != y {
				a.Warnings = append(a.Warnings, prefix+"расхождение: "+label)
			}
		}
		if text.Provider != "" && c.Provider == "" {
			a.Warnings = append(a.Warnings, prefix+"не удалось сопоставить получателя с поставщиком текста")
		}
		compare("поставщик", text.Provider, c.Provider)
		compare("лицевой счёт", text.Account, c.Account)
		compare("период", text.Period, c.Period)
		if text.Amount != nil && c.Amount != nil && *text.Amount != *c.Amount {
			a.Warnings = append(a.Warnings, prefix+"расхождение: сумма к оплате")
		}
	}
	// Do not fill from an ambiguous or malformed payment QR; the text remains available.
	if len(payments) == 1 && len(a.Warnings) == 0 && a.Status == "found" {
		c := payments[0]
		r := &a.Suggestion
		if r.Provider == "" {
			r.Provider = c.Provider
		}
		if r.Account == "" {
			r.Account = c.Account
		}
		if r.Period == "" {
			r.Period = c.Period
		}
		if r.Amount == nil {
			r.Amount = c.Amount
		}
		if r.Provider != "" && r.Account != "" && r.Period != "" && r.Amount != nil {
			r.Status = "recognized"
		} else if r.Account != "" || r.Amount != nil {
			r.Status = "partial"
		}
	}
	return a
}
