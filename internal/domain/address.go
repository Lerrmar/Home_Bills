package domain

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	postalAddress = regexp.MustCompile(`^[0-9]{6}$`)
	addressAtom   = regexp.MustCompile(`^[0-9]+[а-яa-z]?(?:[/][0-9]+[а-яa-z]?)?$`)
	unitNamed     = regexp.MustCompile(`^(квартира|кв|помещение|пом|комната|комн)\s*(.+)$`)
	houseNamed    = regexp.MustCompile(`^(д|дом)\s+(.+)$`)
	cityNamed     = regexp.MustCompile(`^(?:г|город)\s+(.+)$|^(.+)\s+(?:г|город)$`)
	streetNamed   = regexp.MustCompile(`^(ул|улица|проспект|пр|переулок|пер|шоссе|наб|набережная|бульвар|бул|проезд)\s+(.+)$|^(.+)\s+(ул|улица|проспект|пр|переулок|пер|шоссе|наб|набережная|бульвар|бул|проезд)$`)
	regionPart    = regexp.MustCompile(`(?:область| обл| район| р-н|^ло$)$`)
)

func streetType(s string) string {
	switch s {
	case "улица":
		return "ул"
	case "проспект":
		return "пр"
	case "переулок":
		return "пер"
	case "набережная":
		return "наб"
	case "бульвар":
		return "бул"
	}
	return s
}

// AddressKey returns an exact structured key, never a fuzzy match.
// Unparsed qualifiers (building, corpus, settlement, etc.) deliberately require review.
func AddressKey(address string) string {
	if len(address) > 2000 {
		return ""
	}
	t := strings.ToLower(strings.ReplaceAll(address, "ё", "е"))
	t = strings.NewReplacer(".", " ", "№", " ", "\u00a0", " ", "\u202f", " ").Replace(t)
	var city, street, house, unit, kind string
	set := func(p *string, v string) bool {
		if *p != "" {
			return false
		}
		*p = v
		return true
	}
	for _, part := range strings.Split(t, ",") {
		p := strings.Join(strings.Fields(part), " ")
		if p == "" || postalAddress.MatchString(p) || regionPart.MatchString(p) {
			continue
		}
		if m := cityNamed.FindStringSubmatch(p); m != nil {
			v := m[1] + m[2]
			if !set(&city, v) {
				return ""
			}
			continue
		}
		if m := streetNamed.FindStringSubmatch(p); m != nil {
			v := streetType(m[1]+m[4]) + " " + m[2] + m[3]
			if !set(&street, v) {
				return ""
			}
			continue
		}
		if m := houseNamed.FindStringSubmatch(p); m != nil {
			v := strings.ReplaceAll(m[2], " ", "")
			if !addressAtom.MatchString(v) || !set(&house, v) {
				return ""
			}
			continue
		}
		if m := unitNamed.FindStringSubmatch(p); m != nil {
			v := strings.ReplaceAll(m[2], " ", "")
			if !addressAtom.MatchString(v) || !set(&unit, v) {
				return ""
			}
			switch m[1] {
			case "комната", "комн":
				kind = "room"
			case "пом", "помещение":
				kind = "premise"
			default:
				kind = "flat"
			}
			continue
		}
		if addressAtom.MatchString(p) {
			if house == "" {
				house = p
			} else if unit == "" {
				unit = p
				kind = "flat"
			} else {
				return ""
			}
			continue
		}
		return ""
	}
	if city == "" || street == "" || house == "" || unit == "" {
		return ""
	}
	if strings.HasSuffix(unit, "н") && kind != "room" {
		kind = "premise"
	}
	return strings.Join([]string{city, street, house, kind, unit}, "|")
}
func CleanAddress(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}
