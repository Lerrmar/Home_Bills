package domain

import (
	"math"
	"testing"
)

func TestCatalogValidation(t *testing.T) {
	a := Account{PropertyID: 1, ProviderID: 2, Number: " 0000-TEST "}
	if err := a.Normalize(); err != nil || a.Number != "0000-TEST" {
		t.Fatalf("normalization %+v %v", a, err)
	}
	for _, a := range []Account{{PropertyID: 1, ProviderID: 2}, {PropertyID: 0, ProviderID: 2, Number: "foo"}, {PropertyID: 1, ProviderID: 2, Number: "a\nb"}} {
		if a.Normalize() == nil {
			t.Fatal("invalid account accepted")
		}
	}
	for _, n := range []float64{0, -1, math.Inf(1), math.NaN()} {
		p := Property{Name: "Test", Area: &n}
		if p.Normalize() == nil {
			t.Fatal("invalid area accepted")
		}
	}
	for _, site := range []string{"http://example.test", "javascript:alert(1)", "https://user:" + "pw@example.test", "https://example.test/?token=foo", "https://"} {
		p := Provider{Name: "Test", Website: site}
		if p.Normalize() == nil {
			t.Fatalf("invalid website %q", site)
		}
	}
}
