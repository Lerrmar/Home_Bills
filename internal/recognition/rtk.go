package recognition

import (
	"fmt"
	"github.com/Lerrmar/Home_Bills/internal/domain"
	"regexp"
	"strings"
)

var rtkMoneyLine = regexp.MustCompile("^" + money + `(?: *р(?:уб)?\.?)? *$`)

// Read the complete suffix of an explicitly labelled field; a conflicting,
// truncated or malformed occurrence is unknown, never a partial number.
func rtkField(text, label string) (*int64, bool) {
	pattern := regexp.MustCompile(`(?m)` + regexp.QuoteMeta(label) + ` *:? *([^\n]*)$`)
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

// The supported RTK header contains the same complete postal address on the
// first line and in the payer section. Do not select the supplier address.
func rtkAddress(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(lines[1])), "единый платежный документ за ") {
		return ""
	}
	first := domain.CleanAddress(lines[0])
	key := domain.AddressKey(first)
	if key == "" {
		return ""
	}
	payer := false
	result := ""
	for _, line := range lines[2:min(len(lines), 55)] {
		l := strings.TrimSpace(line)
		low := strings.ToLower(l)
		if strings.HasPrefix(low, "сведения о плательщике") {
			payer = true
			continue
		}
		if payer && (strings.HasPrefix(low, "информация о начислениях") || strings.HasPrefix(low, "информация о внесении платы")) {
			break
		}
		if payer && strings.HasPrefix(low, "адрес:") {
			a := domain.CleanAddress(strings.TrimSpace(l[len("Адрес:"):]))
			if domain.AddressKey(a) != key {
				return ""
			}
			result = a
		}
	}
	return result
}

// The zero-only exception requires complete, self-consistent explicit balance
// fields. A printed credit is evidence, not a local payment or a new charge.
func rtkZeroBalance(text string, r domain.Recognition) bool {
	// All matching identity labels must be well-formed and unambiguous.
	accountLines := regexp.MustCompile(`(?m)лицевой счет *: *([^
]*)$`).FindAllStringSubmatch(text, -1)
	accountToken := regexp.MustCompile(`^([0-9]{1,64})(?: +|$)`)
	if len(accountLines) == 0 {
		return false
	}
	for _, line := range accountLines {
		m := accountToken.FindStringSubmatch(line[1])
		if m == nil || m[1] != r.Account {
			return false
		}
	}
	titles := regexp.MustCompile(`(?m)^ *единый платежный документ за +([^
]*)$`).FindAllStringSubmatch(text, -1)
	if len(titles) != 1 {
		return false
	}
	validTitle := false
	for i, month := range months {
		match := regexp.MustCompile("^" + month + ` +([0-9]{4})(?: *г\.?)? *$`).FindStringSubmatch(titles[0][1])
		if match != nil && r.Period == match[1]+"-"+fmt.Sprintf("%02d", i+1) {
			validTitle = true
		}
	}
	if !validTitle {
		return false
	}
	if r.Amount == nil || *r.Amount != 0 || r.Accrued == nil || r.Account == "" || r.Period == "" || rtkAddress(text) == "" {
		return false
	}
	debt, hasDebt := rtkField(text, "задолженность на начало периода")
	advance, hasAdvance := rtkField(text, "аванс на начало периода")
	paid, hasPaid := rtkField(text, "оплачено в текущем периоде")
	endAdvance, hasEndAdvance := rtkField(text, "аванс на конец периода")
	endDebt, hasEndDebt := rtkField(text, "задолженность на конец периода")
	if hasDebt == hasAdvance || !hasPaid || paid == nil || *paid < 0 || hasEndAdvance && hasEndDebt {
		return false
	}
	var opening int64
	if hasDebt {
		if debt == nil || *debt < 0 {
			return false
		}
		opening = *debt
	} else {
		if advance == nil || *advance < 0 {
			return false
		}
		opening = -*advance
	}
	balance := opening + *r.Accrued - *paid
	if balance > 0 {
		return false
	}
	if hasEndDebt && (endDebt == nil || *endDebt != 0 || balance != 0) {
		return false
	}
	if hasEndAdvance {
		return endAdvance != nil && *endAdvance >= 0 && *endAdvance == -balance
	}
	return balance == 0
}
