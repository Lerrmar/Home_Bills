// Package research records a closed vocabulary of structural browser events.
package research

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
)

const MaxEvents = 400
const MaxNodes = 600
const MaxTotalNodes = 18000
const MaxPages = 64
const SchemaVersion = 2

var tags = "html|body|main|nav|header|footer|section|article|aside|div|span|ul|ol|li|table|caption|thead|tbody|tfoot|tr|td|th|h1|h2|h3|h4|h5|h6|a|button|select|option|label|form|details|summary|p|dialog|input|textarea|img|svg|iframe|fieldset|legend|dl|dt|dd|strong|small|em"
var selectorPart = "((" + tags + ")(:nth-of-type\\([1-9][0-9]{0,3}\\))?|\\*:nth-child\\([1-9][0-9]{0,3}\\))"
var selectorPattern = regexp.MustCompile("^" + selectorPart + "( > " + selectorPart + "){0,31}$")
var roles = set("button", "link", "tab", "tablist", "tabpanel", "menu", "menuitem", "combobox", "listbox", "option", "heading", "navigation", "main", "table", "row", "cell", "columnheader", "rowheader", "dialog", "region", "list", "listitem", "none", "checkbox", "radio", "group", "tree", "treeitem", "grid", "gridcell", "alert", "status", "textbox")
var labels = set("receipts", "charges", "accounts", "properties", "period", "download", "pdf", "history", "documents", "next", "previous", "select", "open", "show", "close", "back", "menu", "details", "archive", "services", "print", "unknown", "home", "dashboard", "payments", "profile", "statement", "balance", "month", "year", "date", "amount", "total", "status", "account", "property", "address", "service", "tariff", "consumption", "meter", "filter", "search", "expand", "collapse", "refresh", "all", "settings", "logout", "payment", "help", "notifications", "download_all")
var routes = set("home", "dashboard", "accounts", "properties", "receipts", "charges", "documents", "history", "payments", "profile", "services", "meters", "archive", "statements", "other")
var routeParts = set("home", "dashboard", "accounts", "account", "properties", "property", "receipts", "receipt", "charges", "charge", "documents", "document", "history", "payments", "profile", "services", "meters", "archive", "statements", "billing", "bills", "invoice", "invoices", "list", "details", "lk", "cabinet", "personal", "other", "*")
var classes = set("btn", "button", "btn-primary", "btn-secondary", "btn-link", "nav", "navbar", "nav-link", "nav-item", "menu", "menu-item", "dropdown", "dropdown-menu", "dropdown-item", "table", "table-row", "table-cell", "card", "panel", "modal", "dialog", "active", "selected", "disabled", "hidden", "tabs", "tab", "tab-pane", "accordion", "accordion-item", "accordion-button", "collapse", "expanded", "container", "row", "col", "list-group", "list-group-item", "form-control", "form-select", "pagination", "page-item", "page-link", "mat-button", "mat-tab", "mat-select", "mat-option", "ant-btn", "ant-table", "ant-select", "ant-menu-item", "v-btn", "v-list-item")
var controls = set("button", "submit", "reset", "text", "number", "checkbox", "radio", "select", "date", "month", "search", "file", "other", "masked")
var linkKinds = set("internal", "external", "pdf", "blob", "fragment", "other")
var codes = set("residentid", "epd47", "rtk", "rks")
var guideLabels = set("receipts", "charges", "accounts", "properties", "documents", "history", "archive", "services", "home", "dashboard", "statement")

func set(values ...string) map[string]bool {
	m := make(map[string]bool)
	for _, v := range values {
		m[v] = true
	}
	return m
}

type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}
type Node struct {
	Selector string   `json:"selector"`
	Tag      string   `json:"tag"`
	Role     string   `json:"role,omitempty"`
	Label    string   `json:"label,omitempty"`
	Parent   int      `json:"parent,omitempty"`
	Classes  []string `json:"classes,omitempty"`
	Control  string   `json:"control,omitempty"`
	Link     string   `json:"link,omitempty"`
	Expanded string   `json:"expanded,omitempty"`
	Selected string   `json:"selected,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	Visible  bool     `json:"visible,omitempty"`
	Masked   bool     `json:"masked,omitempty"`
	Guide    bool     `json:"guide,omitempty"`
	Rect     *Rect    `json:"rect,omitempty"`
}
type Event struct {
	Sequence int    `json:"sequence"`
	Kind     string `json:"kind"`
	Page     int    `json:"page,omitempty"`
	Visit    int    `json:"visit,omitempty"`
	Opener   int    `json:"opener,omitempty"`
	Route    string `json:"route,omitempty"`
	Template string `json:"template,omitempty"`
	Node     *Node  `json:"node,omitempty"`
	Nodes    []Node `json:"nodes,omitempty"`
	Download int    `json:"download,omitempty"`
	Format   string `json:"format,omitempty"`
	Clipped  bool   `json:"clipped,omitempty"`
}
type Visit struct {
	ID       int    `json:"id"`
	Page     int    `json:"page"`
	Route    string `json:"route"`
	Template string `json:"template,omitempty"`
}
type Edge struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Kind string `json:"kind"`
}
type Visual struct {
	Page     int    `json:"page"`
	Visit    int    `json:"visit"`
	Sequence int    `json:"sequence"`
	PNG      string `json:"png_base64"`
	Kind     string `json:"kind"`
}
type Report struct {
	Schema    int      `json:"schema"`
	Provider  string   `json:"provider"`
	Events    []Event  `json:"events"`
	Visits    []Visit  `json:"visits"`
	Edges     []Edge   `json:"edges"`
	Visuals   []Visual `json:"visuals"`
	Truncated bool     `json:"truncated"`
}
type Candidate struct {
	Page     int    `json:"page"`
	Visit    int    `json:"visit"`
	Selector string `json:"selector"`
	Label    string `json:"label"`
}
type Recorder struct {
	mu                       sync.Mutex
	report                   Report
	downloads                map[string]int
	nextDownload, totalNodes int
	current                  map[int]int
	opener                   map[int]int
	latest                   map[int][]Candidate
}

func NewRecorder(provider string) *Recorder {
	if !codes[provider] {
		provider = "unknown"
	}
	return &Recorder{report: Report{Schema: SchemaVersion, Provider: provider, Events: []Event{}, Visits: []Visit{}, Edges: []Edge{}, Visuals: []Visual{}}, downloads: map[string]int{}, current: map[int]int{}, opener: map[int]int{}, latest: map[int][]Candidate{}}
}
func (r *Recorder) append(e Event) bool {
	if len(r.report.Events) >= MaxEvents {
		r.report.Truncated = true
		return false
	}
	e.Sequence = len(r.report.Events) + 1
	r.report.Events = append(r.report.Events, e)
	return true
}

var tagSet = regexp.MustCompile("^(" + tags + ")$")

func cleanNode(n Node) (Node, bool) {
	if len(n.Selector) > 1024 || !selectorPattern.MatchString(n.Selector) || (!tagSet.MatchString(n.Tag) && n.Tag != "custom") {
		return Node{}, false
	}
	if !roles[n.Role] {
		n.Role = ""
	}
	if !labels[n.Label] {
		n.Label = ""
	}
	safe := []string{}
	seen := map[string]bool{}
	for _, c := range n.Classes {
		if classes[c] && !seen[c] && len(safe) < 8 {
			safe = append(safe, c)
			seen[c] = true
		}
	}
	n.Classes = safe
	if !controls[n.Control] {
		n.Control = ""
	}
	if !linkKinds[n.Link] {
		n.Link = ""
	}
	if n.Expanded != "true" && n.Expanded != "false" {
		n.Expanded = ""
	}
	if n.Selected != "true" && n.Selected != "false" {
		n.Selected = ""
	}
	if n.Rect != nil {
		b := n.Rect
		if !n.Visible || b.X < 0 || b.Y < 0 || b.W < 1 || b.H < 1 || b.X > 999 || b.Y > 999 || b.W > 1000-b.X || b.H > 1000-b.Y {
			n.Rect = nil
		}
	}
	if n.Parent < 0 || n.Parent > MaxNodes {
		n.Parent = 0
	}
	if n.Tag == "input" || n.Tag == "textarea" || n.Tag == "img" || n.Tag == "svg" || n.Tag == "iframe" || n.Tag == "option" {
		n.Masked = true
		n.Label = "unknown"
	}
	n.Guide = n.Control != "submit" && n.Control != "reset" && n.Link != "external" && n.Link != "pdf" && n.Link != "blob" && n.Guide && n.Visible && !n.Disabled && !n.Masked && guideLabels[n.Label] && (n.Tag == "a" || n.Tag == "button" || n.Role == "tab" || n.Role == "menuitem")
	return n, true
}
func cleanTemplate(s string) string {
	if s == "/" {
		return s
	}
	if len(s) > 160 || len(s) < 2 || s[0] != '/' {
		return ""
	}
	parts := strings.Split(s[1:], "/")
	if len(parts) > 12 {
		return ""
	}
	for _, p := range parts {
		if !routeParts[p] {
			return ""
		}
	}
	return s
}
func (r *Recorder) newVisit(page int, route, template string) {
	if len(r.report.Visits) >= MaxEvents {
		r.report.Truncated = true
		return
	}
	prior := r.current[page]
	id := len(r.report.Visits) + 1
	r.report.Visits = append(r.report.Visits, Visit{ID: id, Page: page, Route: route, Template: template})
	r.current[page] = id
	delete(r.latest, page)
	kind := "navigation"
	if prior == 0 && r.opener[page] > 0 {
		prior = r.current[r.opener[page]]
		kind = "new_tab"
	}
	if prior > 0 {
		r.report.Edges = append(r.report.Edges, Edge{From: prior, To: id, Kind: kind})
	}
}
func (r *Recorder) Accept(page int, payload string) {
	if page < 1 || page > MaxPages || len(payload) > 1400000 {
		return
	}
	var raw struct {
		Kind, Route, Template string
		Node                  Node
		Nodes                 []Node
		Clipped               bool
	}
	if json.Unmarshal([]byte(payload), &raw) != nil {
		return
	}
	e := Event{Page: page, Kind: raw.Kind, Route: raw.Route, Template: cleanTemplate(raw.Template), Clipped: raw.Clipped}
	if !routes[e.Route] {
		e.Route = "other"
	}
	switch e.Kind {
	case "blocked":
		r.ClearCandidates(page)
		return
	case "navigation":
	case "snapshot":
		// Map surviving source indices to compact indices; never emit broken parents.
		remap := map[int]int{}
		for i, n := range raw.Nodes {
			if len(e.Nodes) >= MaxNodes {
				e.Clipped = true
				break
			}
			if n, ok := cleanNode(n); ok {
				n.Parent = remap[n.Parent]
				e.Nodes = append(e.Nodes, n)
				remap[i+1] = len(e.Nodes)
			}
		}
	case "click", "change":
		n, ok := cleanNode(raw.Node)
		if !ok {
			return
		}
		n.Parent = 0
		e.Node = &n
	default:
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.report.Events) >= MaxEvents {
		r.report.Truncated = true
		return
	}
	if e.Kind == "navigation" || r.current[page] == 0 {
		r.newVisit(page, e.Route, e.Template)
	}
	e.Visit = r.current[page]
	if e.Clipped {
		r.report.Truncated = true
	}
	if e.Kind == "snapshot" {
		if r.totalNodes+len(e.Nodes) > MaxTotalNodes {
			r.report.Truncated = true
			return
		}
		r.totalNodes += len(e.Nodes)
		list := []Candidate{}
		for _, n := range e.Nodes {
			if n.Guide && len(list) < 24 {
				list = append(list, Candidate{Page: page, Visit: e.Visit, Selector: n.Selector, Label: n.Label})
			}
		}
		r.latest[page] = list
	}
	if r.append(e) && e.Kind == "snapshot" && len(r.report.Visuals) < 32 {
		if img := layoutPNG(e.Nodes); img != "" {
			r.report.Visuals = append(r.report.Visuals, Visual{Page: page, Visit: e.Visit, Sequence: len(r.report.Events), PNG: img, Kind: "redacted_layout"})
		}
	}
}
func (r *Recorder) Tab(kind string, page, opener int) {
	if page < 1 || page > MaxPages || opener < 0 || opener > MaxPages {
		return
	}
	if kind != "tab_open" && kind != "tab_closed" && kind != "pdf_viewer" && kind != "pdf_candidate" && kind != "tab_external" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if kind == "tab_open" {
		r.opener[page] = opener
	}
	if kind == "tab_closed" || kind == "tab_external" || kind == "pdf_viewer" || kind == "pdf_candidate" {
		delete(r.latest, page)
	}
	// For PDF/external target, represent a map node even if DOM cannot be inspected.
	if (kind == "pdf_viewer" || kind == "pdf_candidate" || kind == "tab_external") && r.current[page] == 0 {
		r.newVisit(page, "other", "")
	}
	r.append(Event{Kind: kind, Page: page, Visit: r.current[page], Opener: opener})
}
func (r *Recorder) Candidates() []Candidate {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Candidate{}
	for p := 1; p <= MaxPages; p++ {
		out = append(out, r.latest[p]...)
	}
	return out
}
func (r *Recorder) Guide(c Candidate) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range r.latest[c.Page] {
		if v == c {
			r.append(Event{Kind: "guide_confirmed", Page: c.Page, Visit: c.Visit, Node: &Node{Selector: c.Selector, Label: c.Label, Tag: "custom"}})
			return true
		}
	}
	return false
}
func (r *Recorder) BeginDownload(guid string, page int, pdf bool) {
	if len(guid) == 0 || len(guid) > 128 || page < 0 || page > MaxPages {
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
	r.append(Event{Kind: "download_started", Page: page, Visit: r.current[page], Download: r.nextDownload, Format: format})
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

func (r *Recorder) ClearCandidates(page int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.latest, page)
}
