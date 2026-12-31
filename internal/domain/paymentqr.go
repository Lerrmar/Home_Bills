package domain

// PaymentQR is an unverified snapshot from an original document. It cannot
// authorise a payment. Fields use case-insensitive keys; raw URLs are inert.
type PaymentQR struct {
	Format   string            `json:"format"`
	Page     int               `json:"page"`
	Fields   map[string]string `json:"fields"`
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
