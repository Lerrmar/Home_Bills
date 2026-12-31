package domain

type WatchSettings struct {
	Folder  string `json:"folder"`
	Enabled bool   `json:"enabled"`
}

type WatchScan struct {
	Report  ImportReport `json:"report"`
	Pending []int64      `json:"pending"`
	Waiting int          `json:"waiting"`
	Message string       `json:"message"`
}
