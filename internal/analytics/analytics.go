// Package analytics calculates local historical statistics, not provider balances.
package analytics

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type Filter struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Property int64  `json:"property"`
	Provider int64  `json:"provider"`
	Account  int64  `json:"account"`
}

func month(s string) (time.Time, error) {
	t, e := time.Parse("2006-01", s)
	if e != nil || t.Year() < 1 || t.Format("2006-01") != s {
		return time.Time{}, errors.New("Укажите корректные месяцы")
	}
	return t, nil
}
func (f Filter) Validate() error {
	a, e := month(f.From)
	if e != nil {
		return e
	}
	b, e := month(f.To)
	if e != nil {
		return e
	}
	if b.Before(a) || b.After(a.AddDate(10, -1, 0)) || b.Year() >= 9999 || f.Property < 0 || f.Provider < 0 || f.Account < 0 {
		return errors.New("Выберите период не более 120 месяцев и корректные фильтры")
	}
	return nil
}

type Account struct {
	ID, PropertyID, ProviderID          int64
	Property, Provider, Number, Service string
	Active                              bool
}
type Bill struct {
	Account                      int64
	Period                       string
	Active, Confirmed, Preferred bool
	Accrued, Payable             *int64
}
type Paid struct {
	Account      int64
	Period, Date string
	Amount       int64
}
type Input struct {
	Accounts   []Account
	Bills      []Bill
	Payments   []Paid
	Unassigned int
}
type Row struct {
	Period   string `json:"period"`
	Account  int64  `json:"account"`
	Property string `json:"property"`
	Provider string `json:"provider"`
	Number   string `json:"number"`
	Service  string `json:"service"`
	Status   string `json:"status"`
	Accrued  *int64 `json:"accrued"`
	Payable  *int64 `json:"payable"`
	PaidFor  int64  `json:"paidFor"`
}
type Totals struct {
	Accrued         *int64 `json:"accrued"`
	Paid            int64  `json:"paid"`
	PositiveAccrued int64  `json:"positiveAccrued"`
	NegativeAccrued int64  `json:"negativeAccrued"`
	CoveredPaid     int64  `json:"coveredPaid"`
	Known           int    `json:"known"`
	Unknown         int    `json:"unknown"`
}
type Group struct {
	Name string `json:"name"`
	Totals
}
type Comparison struct {
	Label    string `json:"label"`
	Previous string `json:"previous"`
	Current  string `json:"current"`
	Old      int64  `json:"old"`
	New      int64  `json:"new"`
	Matched  int    `json:"matched"`
	Total    int    `json:"total"`
}
type Anomaly struct {
	Account  string  `json:"account"`
	Period   string  `json:"period"`
	Baseline int64   `json:"baseline"`
	Actual   int64   `json:"actual"`
	Percent  float64 `json:"percent"`
}
type Forecast struct {
	Period  string `json:"period"`
	Amount  *int64 `json:"amount"`
	Covered int    `json:"covered"`
	Total   int    `json:"total"`
}
type Report struct {
	Filter      Filter       `json:"filter"`
	Unassigned  int          `json:"unassigned"`
	Total       Totals       `json:"total"`
	Months      []Group      `json:"months"`
	Years       []Group      `json:"years"`
	Properties  []Group      `json:"properties"`
	Providers   []Group      `json:"providers"`
	Services    []Group      `json:"services"`
	Rows        []Row        `json:"rows"`
	Comparisons []Comparison `json:"comparisons"`
	Anomalies   []Anomaly    `json:"anomalies"`
	Forecast    Forecast     `json:"forecast"`
}
type key struct {
	id     int64
	period string
}

func add(t *Totals, r Row) {
	if r.Accrued != nil {
		if t.Accrued == nil {
			v := int64(0)
			t.Accrued = &v
		}
		*t.Accrued += *r.Accrued
		t.Known++
		if *r.Accrued > 0 {
			t.PositiveAccrued += *r.Accrued
			// Cap coverage on each account and period before aggregating, never
			// apply a payment for one account to a different account's charge.
			t.CoveredPaid += min(*r.Accrued, max(0, r.PaidFor))
		} else {
			t.NegativeAccrued += *r.Accrued
		}
	} else {
		t.Unknown++
	}
	t.Paid += r.PaidFor
}

// sum is limited to SQLite/JS safe magnitudes by the existing per-bill limit;
// arithmetic in Go uses int64. Guard inputs above a very generous household bound.
const maxRows = 250000

func Build(f Filter, in Input) (Report, error) {
	out := Report{Filter: f, Unassigned: in.Unassigned, Months: []Group{}, Years: []Group{}, Properties: []Group{}, Providers: []Group{}, Services: []Group{}, Rows: []Row{}, Comparisons: []Comparison{}, Anomalies: []Anomaly{}}
	if e := f.Validate(); e != nil {
		return out, e
	}
	if len(in.Bills) > maxRows || len(in.Payments) > maxRows || len(in.Accounts) > 10000 {
		return out, errors.New("Слишком большой архив для одного отчёта")
	}
	start, _ := month(f.From)
	end, _ := month(f.To)
	accounts := map[int64]Account{}
	for _, a := range in.Accounts {
		if (f.Property == 0 || a.PropertyID == f.Property) && (f.Provider == 0 || a.ProviderID == f.Provider) && (f.Account == 0 || a.ID == f.Account) {
			accounts[a.ID] = a
		}
	}
	bills := map[key][]Bill{}
	paidFor := map[key]int64{}
	// Calendar coverage follows observed account/period evidence, not today's
	// catalog activity extrapolated backwards. Comparisons use known matching LS.
	for _, b := range in.Bills {
		if _, ok := accounts[b.Account]; ok && b.Active && b.Period != "" {
			k := key{b.Account, b.Period}
			bills[k] = append(bills[k], b)
		}
	}
	for _, p := range in.Payments {
		if _, ok := accounts[p.Account]; ok && p.Period != "" {
			paidFor[key{p.Account, p.Period}] += p.Amount
		}
	}
	row := func(k key) Row {
		a := accounts[k.id]
		r := Row{Period: k.period, Account: k.id, Property: a.Property, Provider: a.Provider, Number: a.Number, Service: a.Service, Status: "Нет действующей квитанции", PaidFor: paidFor[k]}
		if strings.TrimSpace(r.Service) == "" {
			r.Service = "Без названия услуги"
		}
		bs := bills[k]
		var selected *Bill
		if len(bs) == 1 {
			selected = &bs[0]
		} else if len(bs) > 1 {
			r.Status = "Несколько версий"
			for i := range bs {
				if bs[i].Preferred {
					selected = &bs[i]
					break
				}
			}
		}
		if selected != nil {
			r.Status = "Не подтверждена"
			if selected.Confirmed && selected.Payable != nil {
				r.Payable = selected.Payable
				r.Accrued = selected.Accrued
				r.Status = "Подтверждена"
				if r.Accrued == nil {
					r.Status = "Начисление неизвестно"
				}
			}
		}
		return r
	}
	// Report each account/period with evidence; include gaps within observed span
	// and currently active accounts in selected latest month only as unknown.
	spans := map[int64][2]string{}
	for k := range paidFor {
		z := spans[k.id]
		if z[0] == "" || k.period < z[0] {
			z[0] = k.period
		}
		if k.period > z[1] {
			z[1] = k.period
		}
		spans[k.id] = z
	}
	for k := range bills {
		z := spans[k.id]
		if z[0] == "" || k.period < z[0] {
			z[0] = k.period
		}
		if k.period > z[1] {
			z[1] = k.period
		}
		spans[k.id] = z
	}
	years := map[string]*Group{}
	props, providers, services := map[int64]*Group{}, map[int64]*Group{}, map[string]*Group{}
	get := func(m map[int64]*Group, id int64, name string) *Group {
		if m[id] == nil {
			m[id] = &Group{Name: name}
		}
		return m[id]
	}
	ids := []int64{}
	for id := range accounts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for t := start; !t.After(end); t = t.AddDate(0, 1, 0) {
		p := t.Format("2006-01")
		g := Group{Name: p}
		for _, id := range ids {
			a := accounts[id]
			sp := spans[id]
			k := key{id, p}
			if !(sp[0] != "" && sp[0] <= p && p <= sp[1]) && !(a.Active && p == f.To) {
				continue
			}
			r := row(k)
			out.Rows = append(out.Rows, r)
			if len(out.Rows) > maxRows {
				return out, errors.New("Сократите период или выберите объект")
			}
			add(&g.Totals, r)
			year := p[:4]
			if years[year] == nil {
				years[year] = &Group{Name: year}
			}
			add(&years[year].Totals, r)
			add(&out.Total, r)
			add(&get(props, a.PropertyID, a.Property).Totals, r)
			add(&get(providers, a.ProviderID, a.Provider).Totals, r)
			if services[r.Service] == nil {
				services[r.Service] = &Group{Name: r.Service}
			}
			add(&services[r.Service].Totals, r)
		}
		out.Months = append(out.Months, g)
		if years[p[:4]] == nil {
			years[p[:4]] = &Group{Name: p[:4]}
		}
	}
	for _, g := range years {
		out.Years = append(out.Years, *g)
	}
	for _, g := range props {
		out.Properties = append(out.Properties, *g)
	}
	for _, g := range providers {
		out.Providers = append(out.Providers, *g)
	}
	for _, g := range services {
		out.Services = append(out.Services, *g)
	}
	for _, g := range [][]Group{out.Years, out.Properties, out.Providers, out.Services} {
		sort.Slice(g, func(i, j int) bool { return g[i].Name < g[j].Name })
	}
	compare := func(label string, prev time.Time) {
		c := Comparison{Label: label, Previous: prev.Format("2006-01"), Current: f.To}
		for _, id := range ids {
			a, b := row(key{id, c.Previous}), row(key{id, c.Current})
			if a.Accrued != nil || b.Accrued != nil || accounts[id].Active {
				c.Total++
			}
			if a.Accrued != nil && b.Accrued != nil {
				c.Matched++
				c.Old += *a.Accrued
				c.New += *b.Accrued
			}
		}
		out.Comparisons = append(out.Comparisons, c)
	}
	compare("К предыдущему месяцу", end.AddDate(0, -1, 0))
	compare("К тому же месяцу прошлого года", end.AddDate(-1, 0, 0))
	median := func(id int64, t time.Time) (int64, bool) {
		values := []int64{}
		for i := 0; i < 6; i++ {
			r := row(key{id, t.AddDate(0, -i, 0).Format("2006-01")})
			if r.Accrued == nil {
				break
			}
			values = append(values, *r.Accrued)
		}
		if len(values) < 3 {
			return 0, false
		}
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		n := len(values)
		if n%2 == 1 {
			return values[n/2], true
		}
		return (values[n/2-1] + values[n/2]) / 2, true
	}
	for _, id := range ids {
		a := accounts[id]
		// Scan the report period, but use prior months only for each baseline.
		for t := start; !t.After(end); t = t.AddDate(0, 1, 0) {
			p := t.Format("2006-01")
			r := row(key{id, p})
			base, ok := median(id, t.AddDate(0, -1, 0))
			if ok && base > 0 && r.Accrued != nil && *r.Accrued-base >= 30000 && float64(*r.Accrued-base)/float64(base) >= .30 {
				out.Anomalies = append(out.Anomalies, Anomaly{a.Property + " · " + a.Provider + " · ЛС " + a.Number, p, base, *r.Accrued, 100 * float64(*r.Accrued-base) / float64(base)})
			}
		}
		if !a.Active {
			continue
		}
		out.Forecast.Total++
		if v, ok := median(id, end); ok {
			if out.Forecast.Amount == nil {
				x := int64(0)
				out.Forecast.Amount = &x
			}
			*out.Forecast.Amount += v
			out.Forecast.Covered++
		}
	}
	out.Forecast.Period = end.AddDate(0, 1, 0).Format("2006-01")
	sort.Slice(out.Anomalies, func(i, j int) bool {
		return out.Anomalies[i].Period > out.Anomalies[j].Period || out.Anomalies[i].Period == out.Anomalies[j].Period && out.Anomalies[i].Account < out.Anomalies[j].Account
	})
	// Keep amounts within the 15 significant decimal digits supported by Excel and exact JS integers.
	const maxSafe = int64(999999999999999)
	check := func(t Totals) bool {
		return t.Paid <= maxSafe && t.PositiveAccrued <= maxSafe && t.NegativeAccrued >= -maxSafe && t.CoveredPaid <= maxSafe && (t.Accrued == nil || *t.Accrued <= maxSafe && *t.Accrued >= -maxSafe)
	}
	if !check(out.Total) {
		return Report{}, errors.New("Сумма превышает безопасный предел; сократите выборку")
	}
	for _, gs := range [][]Group{out.Months, out.Years, out.Properties, out.Providers, out.Services} {
		for _, g := range gs {
			if !check(g.Totals) {
				return Report{}, errors.New("Сумма превышает безопасный предел")
			}
		}
	}
	for _, r := range out.Rows {
		if r.PaidFor > maxSafe {
			return Report{}, errors.New("Сумма превышает безопасный предел")
		}
	}
	for _, c := range out.Comparisons {
		if c.Old > maxSafe || c.Old < -maxSafe || c.New > maxSafe || c.New < -maxSafe || c.New-c.Old > maxSafe || c.New-c.Old < -maxSafe {
			return Report{}, errors.New("Сумма превышает безопасный предел")
		}
	}
	if out.Forecast.Amount != nil && (*out.Forecast.Amount > maxSafe || *out.Forecast.Amount < -maxSafe) {
		return Report{}, errors.New("Сумма превышает безопасный предел")
	}
	return out, nil
}
