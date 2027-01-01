package domain

import "errors"

var errQR = errors.New("Некорректная структура QR")

// PaymentQR is an unverified snapshot from an original document. It cannot
// authorise a payment. Fields use case-insensitive keys; raw URLs are inert.
type PaymentQR struct {
	Format   string            `json:"format"`
	Page     int               `json:"page"`
	Fields   map[string]string `json:"fields"`
	HasRaw   bool              `json:"hasRaw,omitempty"` // list projection only
	Raw      string            `json:"raw,omitempty"`
	Provider string            `json:"provider"`
	Account  string            `json:"account"`
	Period   string            `json:"period"`
	Amount   *int64            `json:"amount"`
	Issues   []string          `json:"issues"`
}
type QRInput struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}
type QRAnalysis struct {
	Status     string      `json:"status"`
	Codes      []PaymentQR `json:"codes"`
	Warnings   []string    `json:"warnings"`
	Suggestion Recognition `json:"suggestion"`
}

// NormalizeQR validates the persisted snapshot at the storage boundary. Old
// non-found snapshots may have nil arrays; normalize these without inventing codes.
func (a *QRAnalysis) NormalizeQR() error {
	switch a.Status {
	case "pending", "not_found", "partial", "error", "found":
	default:
		return errQR
	}
	if len(a.Codes) > 32 || len(a.Warnings) > 2048 || (a.Status == "found" && len(a.Codes) == 0) || ((a.Status == "pending" || a.Status == "not_found") && len(a.Codes) > 0) {
		return errQR
	}
	if a.Codes == nil {
		a.Codes = []PaymentQR{}
	}
	if a.Warnings == nil {
		a.Warnings = []string{}
	}
	for _, w := range a.Warnings {
		if len(w) > 8192 {
			return errQR
		}
	}
	for i := range a.Codes {
		c := &a.Codes[i]
		if (c.Format != "ST00012" && c.Format != "url" && c.Format != "unknown") || c.Page < 1 || c.Page > 3 || len(c.Raw) > 8192 || len(c.Fields) > 512 || len(c.Issues) > 2048 || len(c.Account) > 64 || len(c.Provider) > 64 || len(c.Period) > 7 || (c.Amount != nil && (*c.Amount < 0 || *c.Amount > MaxAmount)) {
			return errQR
		}
		if c.Fields == nil {
			c.Fields = map[string]string{}
		}
		if c.Issues == nil {
			c.Issues = []string{}
		}
		for k, v := range c.Fields {
			if len(k) > 256 || len(v) > 4096 {
				return errQR
			}
		}
		for _, v := range c.Issues {
			if len(v) > 8192 {
				return errQR
			}
		}
	}
	r := a.Suggestion
	if len(r.Account) > 256 || len(r.Provider) > 256 || len(r.Period) > 7 || len(r.Status) > 64 {
		return errQR
	}
	for _, v := range []*int64{r.Amount, r.Accrued} {
		if v != nil && (*v < -MaxAmount || *v > MaxAmount) {
			return errQR
		}
	}
	return nil
}
