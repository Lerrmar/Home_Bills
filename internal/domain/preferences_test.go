package domain

import "testing"

func TestPreferencesValidation(t *testing.T) {
	for _, p := range []Preferences{{"system", ""}, {"dark", "2026-12"}, {"light", "2026-01"}} {
		if err := p.Validate(); err != nil {
			t.Errorf("valid %+v: %v", p, err)
		}
	}
	for _, p := range []Preferences{{"", ""}, {"light", "2026-00"}, {"dark", "2026-13"}, {"system", "2026-1"}, {"light", "0000-01"}} {
		if p.Validate() == nil {
			t.Errorf("invalid accepted: %+v", p)
		}
	}
}
