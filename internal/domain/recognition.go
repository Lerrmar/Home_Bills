package domain

// Recognition holds provisional values; nil is unknown, not zero.
type Recognition struct {
	Status              string `json:"status"`
	Provider            string `json:"provider"`
	Account             string `json:"account"`
	Period              string `json:"period"`
	Amount              *int64 `json:"amount"`
	Accrued             *int64 `json:"accrued"`
	ZeroBalanceVerified bool   `json:"zeroBalanceVerified,omitempty"`
}

const MaxAmount int64 = 999999999999
