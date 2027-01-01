package analytics

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func v(n int64) *int64 { return &n }
func TestAnalyticsSelectionComparisonForecast(t *testing.T) {
	a := Account{ID: 1, PropertyID: 1, ProviderID: 1, Property: "Demo", Provider: "Provider", Number: "00001", Service: "Water", Active: true}
	b := Account{ID: 2, PropertyID: 2, ProviderID: 1, Property: "Demo 2", Provider: "Provider", Number: "00002", Active: true}
	in := Input{Accounts: []Account{a, b}}
	for _, p := range []string{"2025-04", "2026-01", "2026-02", "2026-03"} {
		in.Bills = append(in.Bills, Bill{Account: 1, Period: p, Active: true, Confirmed: true, Accrued: v(100000), Payable: v(800000)})
	}
	in.Bills = append(in.Bills, Bill{Account: 1, Period: "2026-04", Active: true, Confirmed: true, Preferred: true, Accrued: v(150000), Payable: v(900000)}, Bill{Account: 1, Period: "2026-04", Active: true, Confirmed: true, Accrued: v(999999), Payable: v(999999)}, Bill{Account: 2, Period: "2026-04", Active: true, Confirmed: true, Payable: v(100000)})
	in.Payments = []Paid{{Account: 1, Period: "2026-03", Date: "2026-04-04", Amount: 40000}, {Account: 2, Period: "2026-04", Date: "2026-05-01", Amount: 6000}}
	r, e := Build(Filter{From: "2026-01", To: "2026-04"}, in)
	if e != nil {
		t.Fatal(e)
	}
	if *r.Total.Accrued != 450000 || r.Total.Paid != 40000 || r.Total.Known != 4 || r.Total.Unknown != 1 {
		t.Fatalf("%+v", r.Total)
	}
	if r.Comparisons[0].Matched != 1 || r.Comparisons[0].New-r.Comparisons[0].Old != 50000 || r.Comparisons[1].Matched != 1 {
		t.Fatal(r.Comparisons)
	}
	if len(r.Anomalies) != 1 || r.Anomalies[0].Percent != 50 {
		t.Fatal(r.Anomalies)
	}
	if r.Forecast.Covered != 1 || r.Forecast.Total != 2 || *r.Forecast.Amount != 100000 {
		t.Fatal(r.Forecast)
	}
	r, e = Build(Filter{From: "2026-04", To: "2026-04", Property: 2}, in)
	if e != nil || r.Total.Accrued != nil || r.Total.Paid != 0 || r.Rows[0].PaidFor != 6000 {
		t.Fatal(r, e)
	}
	// Without selected version, no fabricated monetary fact or estimate.
	in.Bills[4].Preferred = false
	r, e = Build(Filter{From: "2026-04", To: "2026-04", Account: 1}, in)
	if e != nil || r.Total.Accrued != nil || r.Forecast.Amount != nil || len(r.Anomalies) != 0 {
		t.Fatal(r, e)
	}
}
func TestUnknownZeroAndGap(t *testing.T) {
	in := Input{Accounts: []Account{{ID: 1, Active: true}}, Bills: []Bill{{Account: 1, Period: "2026-01", Active: true, Confirmed: true, Accrued: v(0), Payable: v(0)}, {Account: 1, Period: "2026-03", Active: true, Confirmed: true, Accrued: v(-2000), Payable: v(-1000)}}}
	r, e := Build(Filter{From: "2026-01", To: "2026-03"}, in)
	if e != nil || r.Months[0].Accrued == nil || *r.Months[0].Accrued != 0 || r.Months[1].Accrued != nil || r.Forecast.Amount != nil {
		t.Fatal(r, e)
	}
	if _, e = Build(Filter{From: "2000-01", To: "2020-01"}, in); e == nil {
		t.Fatal("unbounded period")
	}
}
func TestXLSXLiteralCells(t *testing.T) {
	r := Report{Filter: Filter{From: "2026-01", To: "2026-01"}, Rows: []Row{{Number: "000001", Property: "=HYPERLINK(1)", Provider: "A & B", Accrued: v(-12345), PaidFor: 234}}}
	var b bytes.Buffer
	if e := WriteXLSX(&b, r); e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, f := range z.File {
		rd, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(rd)
		rd.Close()
		if e != nil {
			t.Fatal(e)
		}
		d := xml.NewDecoder(bytes.NewReader(data))
		for {
			_, e = d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(f.Name, e)
			}
		}
		if f.Name == "xl/worksheets/sheet6.xml" {
			s := string(data)
			found = strings.Contains(s, "000001") && strings.Contains(s, "=HYPERLINK(1)") && strings.Contains(s, "-123.45") && !strings.Contains(s, "<f>")
		}
	}
	if !found {
		t.Fatal("bad sheet")
	}
}
