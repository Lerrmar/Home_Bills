// Package research records only a closed vocabulary of structural browser events.
package research

import (
	"encoding/json"
	"regexp"
	"sync"
)

const MaxEvents = 400
const MaxNodes = 100
const SchemaVersion = 1

var tags = "html|body|main|nav|header|footer|section|article|aside|div|span|ul|ol|li|table|thead|tbody|tr|td|th|h1|h2|h3|h4|a|button|select|label|form|details|summary|p|dialog"
var selectorPart = "((" + tags + ")(:nth-of-type\\([1-9][0-9]{0,3}\\))?|\\*:nth-child\\([1-9][0-9]{0,3}\\))"
var selectorPattern = regexp.MustCompile("^" + selectorPart + "( > " + selectorPart + "){0,23}$")
var roles = set("button", "link", "tab", "menuitem", "combobox", "listbox", "option", "heading", "navigation", "main", "table", "row", "cell", "dialog", "region", "list", "listitem", "none")
var labels = set("receipts", "charges", "accounts", "properties", "period", "download", "pdf", "history", "documents", "next", "previous", "select", "open", "show", "close", "back", "menu", "details", "archive", "services", "print", "unknown")
var routes = set("home", "dashboard", "accounts", "properties", "receipts", "charges", "documents", "history", "payments", "profile", "other")
var codes = set("residentid", "epd47", "rtk", "rks")

func set(values ...string) map[string]bool {
	m := make(map[string]bool)
	for _, v := range values {
		m[v] = true
	}
	return m
}

type Node struct {
	Selector string `json:"selector"`
	Tag      string `json:"tag"`
	Role     string `json:"role,omitempty"`
	Label    string `json:"label,omitempty"`
}
type Event struct {
	Sequence int    `json:"sequence"`
	Kind     string `json:"kind"`
	Page     int    `json:"page,omitempty"`
	Route    string `json:"route,omitempty"`
	Node     *Node  `json:"node,omitempty"`
	Nodes    []Node `json:"nodes,omitempty"`
	Download int    `json:"download,omitempty"`
	Format   string `json:"format,omitempty"`
}
type Report struct {
	Schema    int     `json:"schema"`
	Provider  string  `json:"provider"`
	Events    []Event `json:"events"`
	Truncated bool    `json:"truncated"`
}
type Recorder struct {
	mu           sync.Mutex
	report       Report
	downloads    map[string]int
	nextDownload int
}

func NewRecorder(provider string) *Recorder {
	if !codes[provider] {
		provider = "unknown"
	}
	return &Recorder{report: Report{Schema: SchemaVersion, Provider: provider, Events: []Event{}}, downloads: make(map[string]int)}
}
func (r *Recorder) append(e Event) {
	if len(r.report.Events) >= MaxEvents {
		r.report.Truncated = true
		return
	}
	e.Sequence = len(r.report.Events) + 1
	r.report.Events = append(r.report.Events, e)
}

var tagSet = regexp.MustCompile("^(" + tags + ")$")

func cleanNode(n Node) (Node, bool) {
	if len(n.Selector) > 768 || !selectorPattern.MatchString(n.Selector) || (!tagSet.MatchString(n.Tag) && n.Tag != "custom") {
		return Node{}, false
	}
	if !roles[n.Role] {
		n.Role = ""
	}
	if !labels[n.Label] {
		n.Label = ""
	}
	return n, true
}

// Accept re-validates browser data and builds a new typed event; unknown fields are discarded.
func (r *Recorder) Accept(page int, payload string) {
	if page < 1 || page > 32 || len(payload) > 100000 {
		return
	}
	var raw struct {
		Kind  string
		Route string
		Node  Node
		Nodes []Node
	}
	if json.Unmarshal([]byte(payload), &raw) != nil {
		return
	}
	e := Event{Page: page}
	switch raw.Kind {
	case "navigation", "snapshot", "click", "change":
		e.Kind = raw.Kind
	default:
		return
	}
	if routes[raw.Route] {
		e.Route = raw.Route
	} else {
		e.Route = "other"
	}
	switch e.Kind {
	case "snapshot":
		for _, n := range raw.Nodes {
			if len(e.Nodes) >= MaxNodes {
				break
			}
			if n, ok := cleanNode(n); ok {
				e.Nodes = append(e.Nodes, n)
			}
		}
	case "click", "change":
		n, ok := cleanNode(raw.Node)
		if !ok {
			return
		}
		e.Node = &n
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.append(e)
}
func (r *Recorder) BeginDownload(guid string, page int, pdf bool) {
	if len(guid) == 0 || len(guid) > 128 || page < 1 || page > 32 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.downloads[guid]; ok || len(r.downloads) >= 32 || r.nextDownload >= MaxEvents {
		return
	}
	r.nextDownload++
	r.downloads[guid] = r.nextDownload
	format := "other"
	if pdf {
		format = "pdf"
	}
	r.append(Event{Kind: "download_started", Page: page, Download: r.nextDownload, Format: format})
}
func (r *Recorder) EndDownload(guid, state string) {
	if state != "completed" && state != "canceled" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.downloads[guid]
	if !ok {
		return
	}
	delete(r.downloads, guid)
	r.append(Event{Kind: "download_" + state, Download: id})
}
func (r *Recorder) Count() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.report.Events) }
func (r *Recorder) JSON() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, _ := json.MarshalIndent(r.report, "", "  ")
	return string(data)
}
