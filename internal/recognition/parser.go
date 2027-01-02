// Package recognition parses local PDF text, never payment barcodes or external data.
package recognition

import (
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const money = `(-?[0-9]+(?: [0-9]{3})*[,.][0-9]{2})`

var months = []string{"январ[ья]", "феврал[ья]", "март[а]?", "апрел[ья]", "ма[йя]", "июн[ья]", "июл[ья]", "август[а]?", "сентябр[ья]", "октябр[ья]", "ноябр[ья]", "декабр[ья]"}

func unique(text, pattern string, convert func([]string) string) string {
	var result string
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1) {
		v := convert(m)
		if v == "" {
			continue
		}
		if result != "" && result != v {
			return ""
		}
		result = v
	}
	return result
}
func first(m []string) string { return m[1] }
func cents(s string) *int64 {
	s = strings.NewReplacer(" ", "", ",", ".").Replace(s)
	part := strings.Split(s, ".")
	if len(part) != 2 || len(part[1]) != 2 {
		return nil
	}
	n, e := strconv.ParseInt(part[0]+part[1], 10, 64)
	if e != nil || n < -domain.MaxAmount || n > domain.MaxAmount {
		return nil
	}
	return &n
}

// Read each explicitly labelled amount in full, including malformed repeats.
// Missing fields are distinct from present but ambiguous values.
func printedAmount(text, label string) (*int64, bool) {
	pattern := regexp.MustCompile(`(?m)^ *` + label + ` *([^\n]*)$`)
	var value *int64
	found := false
	for _, m := range pattern.FindAllStringSubmatch(text, -1) {
		found = true
		parsed := rtkMoneyLine.FindStringSubmatch(strings.TrimSpace(m[1]))
		if parsed == nil {
			return nil, true
		}
		n := cents(parsed[1])
		if n == nil || value != nil && *value != *n {
			return nil, true
		}
		value = n
	}
	return value, found
}

// A dash in the supported Resident ID total is not an arbitrary missing value.
// Require a consistent printed total, plus a nonpositive current charge or an
// explicitly printed credit covering the charge. Routing still requires an
// independent, matching payment QR, including Sum=0; a dash alone is not enough.
var residentTotalLine = regexp.MustCompile(`(?m)^ *всего к оплате *:?[ ]*([^\n]*)$`)
var residentRubles = regexp.MustCompile(`^(-?[0-9]+(?: [0-9]{3})*) *р\.? *([0-9]{2}) *к\.?$`)
var residentCreditLine = regexp.MustCompile(`(?m)^ *переплата на ([0-9]{2}\.[0-9]{2}\.[0-9]{4}) *: *([^\n]*)$`)
var residentDecimal = regexp.MustCompile("^" + money + "$")

func residentMoney(s string) *int64 {
	s = strings.TrimSpace(s)
	if m := residentRubles.FindStringSubmatch(s); m != nil {
		return cents(m[1] + "." + m[2])
	}
	// Explicit numeric zero is also used in some exports.
	if residentDecimal.MatchString(s) {
		return cents(s)
	}
	return nil
}
func residentCredit(header, period string) *int64 {
	var credit *int64
	for _, m := range residentCreditLine.FindAllStringSubmatch(header, -1) {
		date, e := time.Parse("02.01.2006", m[1])
		if e != nil || date.Format("2006-01") != period {
			return nil
		}
		v := residentMoney(m[2])
		if v == nil || *v < 0 || (credit != nil && *credit != *v) {
			return nil
		}
		credit = v
	}
	return credit
}
func residentPayable(header, period string, accrued *int64) *int64 {
	var result *int64
	for _, m := range residentTotalLine.FindAllStringSubmatch(header, -1) {
		value := strings.TrimSpace(m[1])
		v := residentMoney(value)
		if value == "-" || value == "–" || value == "—" {
			credit := residentCredit(header, period)
			if period == "" || accrued == nil || (*accrued > 0 && (credit == nil || *credit < *accrued)) {
				return nil
			}
			zero := int64(0)
			v = &zero
		}
		if v == nil || (result != nil && *result != *v) {
			return nil
		}
		result = v
	}
	return result
}

// Read each explicitly labelled RKS block, not just its first occurrence.
// Keep the supported layout: boxed total within eight lines, and the exact
// detail row two lines after its header. A malformed or conflicting repeat
// cannot supply reliable money fields even when the QR matches one value.
func rksAmounts(text string) (payable, accrued *int64) {
	lines := strings.Split(text, "\n")
	boxed := regexp.MustCompile("^ *" + money + " *руб\\.? *$")
	detail := regexp.MustCompile(`^[^\n]*[0-9]{2}\.[0-9]{2}\.[0-9]{4} +` + money + ` +` + money + ` +` + money + ` *$`)
	const boxLabel = "сумма к оплате"
	const rowLabel = "дата последней оплаты сумма к оплате, руб"
	var row *[3]int64
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case boxLabel:
			var value *int64
			for j := i + 1; j < len(lines) && j <= i+8; j++ {
				label := strings.TrimSpace(lines[j])
				if label == boxLabel || label == rowLabel {
					break
				}
				if m := boxed.FindStringSubmatch(lines[j]); m != nil {
					value = cents(m[1])
					break
				}
			}
			if value == nil || payable != nil && *payable != *value {
				return nil, nil
			}
			payable = value
		case rowLabel:
			if i+2 >= len(lines) {
				return nil, nil
			}
			m := detail.FindStringSubmatch(lines[i+2])
			if len(m) != 4 {
				return nil, nil
			}
			x, y, z := cents(m[1]), cents(m[2]), cents(m[3])
			if x == nil || y == nil || z == nil || *x+*y > domain.MaxAmount || *x+*y < -domain.MaxAmount {
				return nil, nil
			}
			current := [3]int64{*x, *y, *z}
			if row != nil && *row != current {
				return nil, nil
			}
			row = &current
		}
	}
	if row != nil {
		if payable != nil && *payable != row[2] {
			return nil, nil
		}
		n := row[0] + row[1]
		accrued = &n
	}
	return payable, accrued
}

func Parse(text string) domain.Recognition {
	r := domain.Recognition{Status: "manual"}
	if len(text) > 2000000 {
		return r
	}
	t := strings.NewReplacer("ё", "е", "\u00a0", " ", "\u202f", " ", "\r", "", "−", "-").Replace(strings.ToLower(text))
	// Normalize horizontal spacing, preserving line boundaries for label matching.
	t = regexp.MustCompile(`[\t ]+`).ReplaceAllString(t, " ")
	lines := strings.Split(t, "\n")
	if len(lines) > 55 {
		lines = lines[:55]
	}
	header := strings.Join(lines, "\n")
	candidates := []struct{ code, marker string }{{"residentid", `бизнес сити дом|resident ?id`}, {"epd47", `еирц ло|lk\.epd47\.ru`}, {"rtk", `теплосетевая компания`}, {"rks", `ркс[-– ]энерго`}}
	for _, c := range candidates {
		if regexp.MustCompile(c.marker).MatchString(t) {
			if r.Provider != "" {
				return domain.Recognition{Status: "manual"}
			}
			r.Provider = c.code
		}
	}
	if r.Provider == "" {
		return r
	}
	r.Status = "partial"
	periodText := ""
	malformedAccrued := false
	var present bool
	switch r.Provider {
	case "residentid":
		r.Account = unique(header, `л/с +([0-9]+)`, first)
		periodText = unique(t, `(?m)^ *начислено за +([а-я]+ +[0-9]{4})(?: |$)`, first)
		r.Accrued, present = printedAmount(t, `начислено за +[а-я]+ +[0-9]{4}`)
		malformedAccrued = present && r.Accrued == nil
	case "epd47":
		r.Account = unique(header, `счет на оплату по лс +([0-9]+)`, first)
		periodText = unique(header, `счет на оплату по лс +[0-9]+ +([^\n]+)`, first)
		r.Amount, _ = printedAmount(t, `итого к оплате за жку *:`)
		r.Accrued, present = printedAmount(t, `начислено за период *:`)
		malformedAccrued = present && r.Accrued == nil
	case "rtk":
		r.Account = unique(header, `лицевой счет *: +([0-9]+)`, first)
		periodText = unique(header, `единый платежный документ за +([^\n]+)`, first)
		r.Amount, _ = rtkField(t, "всего к оплате")
		r.Accrued, present = rtkField(t, "начислено в текущем периоде")
		malformedAccrued = present && r.Accrued == nil
	case "rks":
		r.Account = unique(header, `лицевой счет *: +([0-9]+)`, first)
		periodText = unique(header, `(?m)^за +([^\n]+)`, first)
		r.Amount, r.Accrued = rksAmounts(t)
	}
	for i, m := range months {
		v := unique(periodText, m+` +([0-9]{4})`, first)
		if v != "" {
			p := v + "-" + strconv.FormatInt(int64(101+i), 10)[1:]
			if (domain.Preferences{Theme: "system", Period: p}).Validate() == nil {
				if r.Period != "" && r.Period != p {
					r.Period = ""
					break
				}
				r.Period = p
			}
		}
	}
	if r.Provider == "residentid" {
		r.Amount = residentPayable(t, r.Period, r.Accrued)
	}
	if r.Provider == "rtk" {
		// Keep full-text conflicting repeats out of the automatic path.
		r.Account = unique(t, `лицевой счет *: +([0-9]+)`, first)
		if rtkZeroBalance(t, r) {
			r.ZeroBalanceVerified = true
		}
	}
	// A malformed printed charge must not permit auto-confirmation even when the QR total agrees.
	if malformedAccrued {
		r.Amount = nil
		r.ZeroBalanceVerified = false
	}
	if r.Account != "" && r.Period != "" && r.Amount != nil {
		r.Status = "recognized"
	}
	return r
}

// PremisesAddress uses only a provider's explicitly identified recipient line.
// Never treat the supplier's legal or mailing address as the property.
func PremisesAddress(text, provider string) string {
	if len(text) > 2000000 {
		return ""
	}
	if provider == "rtk" {
		return rtkAddress(text)
	}
	if provider != "rks" {
		return ""
	}
	for _, line := range strings.Split(text, "\n")[:min(5, len(strings.Split(text, "\n")))] {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "куда:") {
			continue
		}
		a := strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
		a = regexp.MustCompile(`,\s*[А-Яа-яЁё]+\s+[0-9]{4}\s*г\.?\s*$`).ReplaceAllString(a, "")
		return domain.CleanAddress(a)
	}
	return ""
}
