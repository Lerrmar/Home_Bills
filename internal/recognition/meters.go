package recognition

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// MeterReading carries only literal fields from a known individual meter table.
// Previous/current and consumption are distinct; absent values remain empty.
type MeterReading struct {
	Resource     string `json:"resource"`
	Meter        string `json:"meter"`
	Unit         string `json:"unit"`
	Previous     string `json:"previous"`
	PreviousDate string `json:"previousDate"`
	Current      string `json:"current"`
	CurrentDate  string `json:"currentDate"`
	Usage        string `json:"usage"`
}

const datePattern = `([0-9]{2}\.[0-9]{2}\.[0-9]{4})`
const decimalPattern = `([0-9]{1,12}(?: [0-9]{3}){0,3}(?:[.,] ?[0-9]{1,6})?)`

var electricRow = regexp.MustCompile(`(?i)^электроэнергия\s*\(\s*(ночная|дневная)\s*\)\s+([0-9]{5,24})\s+` + datePattern + `\s+` + decimalPattern + `\s+` + datePattern + `\s+` + decimalPattern + `\s+` + datePattern + `\s+[0-9]+(?:[.,][0-9]+)?\s+` + decimalPattern + `$`)
var heatingRow = regexp.MustCompile(`(?i)(?:^|\s)(гвс|отопление)\s+([0-9]{5,24})\s+` + datePattern + `\s+по счетчику\s+` + datePattern + `\s+` + decimalPattern + `$`)
var waterHeader = regexp.MustCompile(`(?i)^([0-9]{5,24})\s+(?:(холодное|горячее)\s+)?водоснабжение$`)
var waterInline = regexp.MustCompile(`^([0-9]{5,24})\s+([0-9]{2}\.\s*[0-9]{2}\.[0-9]{4})\s+` + decimalPattern + `$`)
var waterRow = regexp.MustCompile(`^([0-9]{2}\.\s*[0-9]{2}\.[0-9]{4})\s+` + decimalPattern + `$`)

func meterValue(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", ".")
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || n < 0 || n > 999999999999 {
		return ""
	}
	return s
}
func meterDate(s string) string {
	t, e := time.Parse("02.01.2006", strings.ReplaceAll(s, " ", ""))
	if e != nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func hasMeterWord(s, word string) bool {
	for _, field := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if field == word {
			return true
		}
	}
	return false
}

// Only positive individual meter headings may start a section or end an
// ODPU block. A sentence mentioning an absent IPU is not a heading.
func individualMeterHeading(s string) bool {
	s = strings.TrimSuffix(s, ":")
	switch s {
	case "ипу", "индивидуальные приборы учета", "показания ипу", "показания по ипу", "показания индивидуальных приборов учета", "сведения об индивидуальных приборах учета":
		return true
	}
	return s == "ипу предыдущее" || s == "ипу предыдущее показание" ||
		s == "информация об индивидуальном приборе учета" || s == "информация об индивидуальном приборе учета (ипу) электрической энергии" || s == "информация об индивидуальном приборе учета электрической энергии"
}

// ParseMeters deliberately refuses generic numbers, common-house meters and
// ambiguous tables. RTK and EPD previous values must never become current.
func ParseMeters(text string) []MeterReading {
	out := []MeterReading{}
	if len(text) > 800000 {
		return out
	}
	sections := strings.Split(strings.ReplaceAll(text, "\u00a0", " "), "\n")
	electric, heat, water := false, false, false
	common, individual := false, false
	waterKind := ""
	pendingMeter, pendingKind := "", ""
	var pendingReading MeterReading
	seen := map[string]bool{}
	for _, raw := range sections {
		line := strings.Join(strings.Fields(raw), " ")
		lower := strings.ReplaceAll(strings.ToLower(line), "ё", "е")
		// A common-house heading invalidates every pending table. Generic
		// column headers cannot re-enable an individual meter parser.
		if strings.Contains(lower, "общедомов") || hasMeterWord(lower, "одпу") || strings.Contains(lower, "коллективн") {
			common, individual = true, false
			electric, heat, water = false, false, false
			waterKind, pendingMeter, pendingKind = "", "", ""
			pendingReading = MeterReading{}
			continue
		}
		if individualMeterHeading(lower) {
			common, individual = false, true
		}
		if common {
			continue
		}
		if individualMeterHeading(lower) && strings.Contains(lower, "электрической энергии") {
			electric = true
			continue
		}
		if strings.Contains(lower, "об общедомовом потреблении") || strings.Contains(lower, "расшифровка размера платы") {
			electric = false
		}
		if individual && strings.Contains(lower, "предыдущее") {
			heat = true
		}
		if strings.Contains(lower, "суммарный объем") || strings.Contains(lower, "расшифровка размера платы") {
			heat, individual = false, false
		}
		if lower == "приборы учета" {
			water = true
			continue
		}
		if strings.Contains(lower, "расшифровка сч") {
			water = false
			pendingMeter = ""
		}
		var r MeterReading
		if electric {
			if m := electricRow.FindStringSubmatch(line); m != nil {
				r = MeterReading{Resource: "Электроэнергия (" + strings.ToLower(m[1]) + ")", Meter: m[2], Unit: "кВт·ч", Previous: meterValue(m[4]), PreviousDate: meterDate(m[5]), Current: meterValue(m[6]), CurrentDate: meterDate(m[7]), Usage: meterValue(m[8])}
				if r.Previous == "" || r.Current == "" || r.Usage == "" || r.PreviousDate == "" || r.CurrentDate == "" || r.CurrentDate < r.PreviousDate {
					continue
				}
			}
		}
		if heat && r.Meter == "" {
			if m := heatingRow.FindStringSubmatch(line); m != nil {
				kind := "Отопление"
				if strings.EqualFold(m[1], "гвс") {
					kind = "ГВС"
				}
				// The RTK meter table does not explicitly identify its unit.
				r = MeterReading{Resource: kind, Meter: m[2], Previous: meterValue(m[5]), PreviousDate: meterDate(m[4])}
				if r.Previous == "" || r.PreviousDate == "" {
					continue
				}
			}
		}
		if water && r.Meter == "" {
			if pendingReading.Meter != "" {
				if lower == "водоснабжение" {
					r = pendingReading
				}
				pendingReading = MeterReading{}
			}
			if r.Meter == "" && waterKind != "" {
				if m := waterInline.FindStringSubmatch(line); m != nil && meterDate(m[2]) != "" {
					kind := "Холодное водоснабжение"
					if waterKind == "горячее" {
						kind = "Горячее водоснабжение"
					}
					pendingReading = MeterReading{Resource: kind, Meter: m[1], Previous: meterValue(m[3])}
					waterKind = ""
					continue
				}
			}
			if lower == "холодное" || lower == "горячее" {
				waterKind = lower
				continue
			}
			if m := waterHeader.FindStringSubmatch(line); m != nil {
				pendingMeter = m[1]
				pendingKind = waterKind
				if m[2] != "" {
					pendingKind = strings.ToLower(m[2])
				}
				waterKind = ""
				continue
			}
			if pendingMeter != "" {
				if m := waterRow.FindStringSubmatch(line); m != nil && pendingKind != "" && meterDate(m[1]) != "" {
					kind := "Холодное водоснабжение"
					if pendingKind == "горячее" {
						kind = "Горячее водоснабжение"
					}
					r = MeterReading{Resource: kind, Meter: pendingMeter, Previous: meterValue(m[2])}
				}
				pendingMeter, pendingKind = "", ""
			}
		}
		if r.Meter == "" || r.Previous == "" && r.Current == "" {
			continue
		}
		k := r.Resource + "|" + r.Meter
		if seen[k] { // repeated/ambiguous readings: discard rather than pick one
			for i := range out {
				if out[i].Resource+"|"+out[i].Meter == k {
					out[i].Meter = ""
				}
			}
			continue
		}
		seen[k] = true
		out = append(out, r)
		if len(out) >= 100 {
			break
		}
	}
	result := []MeterReading{}
	for _, r := range out {
		if r.Meter != "" {
			result = append(result, r)
		}
	}
	return result
}
