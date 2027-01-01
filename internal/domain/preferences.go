package domain

import (
	"errors"
	"time"
)

const Version = "0.9.14.2"

// Preferences contains UI choices only; it never stores personal or payment data.
type Preferences struct {
	Theme  string `json:"theme"`
	Period string `json:"period"` // YYYY-MM or empty (current month)
}

func DefaultPreferences() Preferences { return Preferences{Theme: "system"} }

func (p Preferences) Validate() error {
	switch p.Theme {
	case "system", "light", "dark":
	default:
		return errors.New("Неизвестная цветовая тема")
	}
	if p.Period != "" {
		t, err := time.Parse("2006-01", p.Period)
		if err != nil || t.Year() < 1 || t.Format("2006-01") != p.Period {
			return errors.New("Неверный расчетный период")
		}
	}
	return nil
}

// State is the minimal read model for the first stage. No invoice totals are invented.
type State struct {
	Version       string      `json:"version"`
	SchemaVersion int         `json:"schemaVersion"`
	Preferences   Preferences `json:"preferences"`
	CurrentPeriod string      `json:"currentPeriod"`
}
