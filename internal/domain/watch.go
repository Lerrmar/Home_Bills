package domain

type WatchSettings struct {
	Folder          string `json:"folder"`
	Enabled         bool   `json:"enabled"`
	IntervalSeconds int    `json:"intervalSeconds"`
}

type WatchScan struct {
	Report  ImportReport `json:"report"`
	Pending []int64      `json:"pending"`
	Waiting int          `json:"waiting"`
	Message string       `json:"message"`
}

func (p WatchSettings) ValidInterval() bool {
	switch p.IntervalSeconds {
	case 30, 60, 300, 900:
		return true
	}
	return false
}
