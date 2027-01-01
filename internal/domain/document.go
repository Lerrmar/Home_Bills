package domain

import "errors"

const MaxPDFBytes = 25 * 1024 * 1024
const MaxImportFiles = 200

var ErrDocumentLink = errors.New("Выберите действующий объект и лицевой счёт, принадлежащий ему")
var ErrAccountHasDocuments = errors.New("Сначала перепроверьте и перепривяжите документы: нельзя менять объект или реквизиты счёта с подтверждёнными квитанциями")

type Document struct {
	ID                 int64       `json:"id"`
	SHA256             string      `json:"sha256"`
	OriginalName       string      `json:"originalName"`
	Size               int64       `json:"size"`
	ImportedAt         string      `json:"importedAt"`
	Source             string      `json:"source"`
	PropertyID         *int64      `json:"propertyId"`
	AccountID          *int64      `json:"accountId"`
	Period             string      `json:"period"`
	Active             bool        `json:"active"`
	Recognition        Recognition `json:"recognition"`
	QR                 QRAnalysis  `json:"qr"`
	Amount             *int64      `json:"amount"`
	Accrued            *int64      `json:"accrued"`
	Confirmed          bool        `json:"confirmed"`
	Preferred          bool        `json:"preferred"`
	ConfirmationSource string      `json:"confirmationSource"`
	AutoStatus         string      `json:"autoStatus"`
	DetectedAddress    string      `json:"detectedAddress"`
}

type DocumentLink struct {
	ID         int64  `json:"id"`
	PropertyID *int64 `json:"propertyId"`
	AccountID  *int64 `json:"accountId"`
	Period     string `json:"period"`
	Amount     *int64 `json:"amount"`
	Accrued    *int64 `json:"accrued"`
	Confirmed  bool   `json:"confirmed"`
	Preferred  bool   `json:"preferred"`
}

func (l DocumentLink) Validate() error {
	if l.ID <= 0 || (l.PropertyID != nil && *l.PropertyID <= 0) || (l.AccountID != nil && (*l.AccountID <= 0 || l.PropertyID == nil)) {
		return ErrDocumentLink
	}
	for _, v := range []*int64{l.Amount, l.Accrued} {
		if v != nil && (*v < -MaxAmount || *v > MaxAmount) {
			return errors.New("Сумма вне допустимого диапазона")
		}
	}
	if l.Confirmed && (l.AccountID == nil || l.Period == "" || l.Amount == nil) {
		return errors.New("Для подтверждения укажите ЛС, период и сумму к оплате")
	}
	if l.Preferred && !l.Confirmed {
		return errors.New("Сначала подтвердите квитанцию")
	}
	return (Preferences{Theme: "system", Period: l.Period}).Validate()
}

type ImportItem struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	DocumentID int64  `json:"documentId"`
}
type ImportReport struct {
	Items      []ImportItem `json:"items"`
	Added      int          `json:"added"`
	Duplicates int          `json:"duplicates"`
	Failed     int          `json:"failed"`
	Truncated  bool         `json:"truncated"`
}

func (r *ImportReport) Add(i ImportItem) {
	r.Items = append(r.Items, i)
	switch i.Status {
	case "added":
		r.Added++
	case "duplicate":
		r.Duplicates++
	default:
		r.Failed++
	}
}

// BillingSnapshot is a consistent list projection for the UI.
type BillingSnapshot struct {
	Documents []Document `json:"documents"`
	Catalog   Catalog    `json:"catalog"`
	Payments  []Payment  `json:"payments"`
}
