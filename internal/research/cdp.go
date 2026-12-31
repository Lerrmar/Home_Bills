package research

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var browserPath = regexp.MustCompile("^/devtools/browser/[a-fA-F0-9-]{16,64}$")

func Endpoint(portFile string) (string, error) {
	if len(portFile) > 256 {
		return "", errors.New("invalid endpoint")
	}
	lines := strings.Split(strings.TrimSpace(portFile), "\n")
	if len(lines) != 2 {
		return "", errors.New("invalid endpoint")
	}
	p, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	path := strings.TrimSpace(lines[1])
	if err != nil || p < 1024 || p > 65535 || !browserPath.MatchString(path) {
		return "", errors.New("invalid endpoint")
	}
	return "ws://127.0.0.1:" + strconv.Itoa(p) + path, nil
}
func validEndpoint(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "ws" || u.Hostname() != "127.0.0.1" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !browserPath.MatchString(u.Path) {
		return false
	}
	p, e := strconv.Atoi(u.Port())
	return e == nil && p >= 1024 && p <= 65535
}
func allowedURL(raw string, hosts []string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	for _, h := range hosts {
		if u.Hostname() == h {
			return true
		}
	}
	return false
}

type message struct {
	ID      int             `json:"id"`
	Method  string          `json:"method"`
	Session string          `json:"sessionId"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}
type Client struct {
	ws      *websocket.Conn
	done    chan struct{}
	mu      sync.Mutex
	seq     int
	pending map[int]chan message
	handler func(message)
	capture *capture
	writeMu sync.Mutex
}

func Connect(ctx context.Context, endpoint string) (*Client, error) {
	if !validEndpoint(endpoint) {
		return nil, errors.New("unsafe endpoint")
	}
	d := websocket.Dialer{HandshakeTimeout: 3 * time.Second, NetDialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext}
	// No HTTP proxy, no Origin override, no arbitrary target endpoint.
	ws, _, err := d.DialContext(ctx, endpoint, nil)
	if err != nil {
		return nil, errors.New("CDP unavailable")
	}
	ws.SetReadLimit(2 << 20)
	c := &Client{ws: ws, done: make(chan struct{}), pending: make(map[int]chan message)}
	go c.read()
	return c, nil
}
func (c *Client) read() {
	defer close(c.done)
	for {
		var m message
		if e := c.ws.ReadJSON(&m); e != nil {
			return
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		h := c.handler
		c.mu.Unlock()
		if m.ID != 0 && ch != nil {
			select {
			case ch <- m:
			default:
			}
		} else if m.Method != "" && h != nil {
			h(m)
		}
	}
}
func (c *Client) call(ctx context.Context, session, method string, params any, out any) error {
	if ctx.Err() != nil {
		return errors.New("CDP canceled")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	c.mu.Lock()
	c.seq++
	id := c.seq
	ch := make(chan message, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if session != "" {
		req["sessionId"] = session
	}
	c.writeMu.Lock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
	e := c.ws.WriteJSON(req)
	c.writeMu.Unlock()
	if e != nil {
		return errors.New("CDP write failed")
	}
	select {
	case <-ctx.Done():
		return errors.New("CDP timeout")
	case <-c.done:
		return errors.New("CDP closed")
	case m := <-ch:
		if len(m.Error) > 0 && string(m.Error) != "null" {
			return errors.New("CDP command rejected")
		}
		if out != nil && json.Unmarshal(m.Result, out) != nil {
			return errors.New("CDP invalid response")
		}
		return nil
	}
}
func (c *Client) CloseBrowser() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = c.call(ctx, "", "Browser.close", nil, nil)
	_ = c.ws.Close()
}
func (c *Client) Close() { _ = c.ws.Close() }

type page struct {
	number   int
	frame    string
	allowed  bool
	contexts map[int]string
	frames   map[string]bool
}
type capture struct {
	mu       sync.Mutex
	pages    map[string]*page
	targets  map[string]string
	hosts    []string
	recorder *Recorder
	next     int
	tracked  map[string]int
	kinds    map[string]string
	openers  map[string]int
}

type targetInfo struct{ TargetID, Type, URL, OpenerID string }

func trustedURL(raw string, hosts []string) bool {
	return allowedURL(strings.TrimPrefix(raw, "blob:"), hosts)
}
func (s *capture) track(t targetInfo) int {
	if t.Type != "page" || t.TargetID == "" {
		return 0
	}
	n := s.tracked[t.TargetID]
	opener := s.tracked[t.OpenerID]
	if n == 0 {
		if (!trustedURL(t.URL, s.hosts) && opener == 0) || s.next >= MaxPages {
			return 0
		}
		s.next++
		n = s.next
		s.tracked[t.TargetID] = n
		s.openers[t.TargetID] = opener
		s.recorder.Tab("tab_open", n, opener)
	}
	kind := ""
	if trustedURL(t.URL, s.hosts) {
		u, _ := url.Parse(strings.TrimPrefix(t.URL, "blob:"))
		if strings.HasPrefix(t.URL, "blob:") || strings.HasSuffix(strings.ToLower(u.Path), ".pdf") {
			kind = "pdf_candidate"
		}
	} else if t.URL != "" && t.URL != "about:blank" {
		kind = "tab_external"
	}
	if kind != "" && s.kinds[t.TargetID] != kind {
		s.recorder.Tab(kind, n, s.openers[t.TargetID])
	}
	if kind == "tab_external" || kind == "pdf_candidate" {
		if p := s.pages[s.targets[t.TargetID]]; p != nil {
			p.allowed = false
		}
	}
	s.kinds[t.TargetID] = kind
	return n
}

type frameTree struct {
	Frame       struct{ ID, URL, MimeType string }
	ChildFrames []frameTree
}

func frames(t frameTree, out map[string]bool) {
	if t.Frame.ID != "" {
		out[t.Frame.ID] = true
	}
	for _, f := range t.ChildFrames {
		frames(f, out)
	}
}
func (s *capture) event(m message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pages[m.Session]
	switch m.Method {
	case "Target.targetCreated", "Target.targetInfoChanged":
		var v struct{ TargetInfo targetInfo }
		if json.Unmarshal(m.Params, &v) == nil {
			s.track(v.TargetInfo)
		}
	case "Target.targetDestroyed":
		var v struct{ TargetID string }
		if json.Unmarshal(m.Params, &v) == nil {
			if n := s.tracked[v.TargetID]; n > 0 {
				s.recorder.Tab("tab_closed", n, s.openers[v.TargetID])
				delete(s.tracked, v.TargetID)
				delete(s.kinds, v.TargetID)
				delete(s.openers, v.TargetID)
			}
			delete(s.pages, s.targets[v.TargetID])
			delete(s.targets, v.TargetID)
		}
	case "Page.frameAttached", "Page.frameDetached":
		if p != nil {
			var v struct{ FrameID string }
			if json.Unmarshal(m.Params, &v) == nil {
				if m.Method == "Page.frameAttached" {
					p.frames[v.FrameID] = true
				} else {
					delete(p.frames, v.FrameID)
				}
			}
		}
	case "Page.frameNavigated":
		if p == nil {
			return
		}
		var v struct {
			Frame struct{ ID, ParentID, URL, MimeType string }
		}
		if json.Unmarshal(m.Params, &v) == nil && v.Frame.ParentID == "" {
			p.frame = v.Frame.ID
			p.frames = map[string]bool{p.frame: true}
			s.recorder.ClearCandidates(p.number)
			p.allowed = allowedURL(v.Frame.URL, s.hosts)
			if trustedURL(v.Frame.URL, s.hosts) && v.Frame.MimeType == "application/pdf" {
				s.recorder.Tab("pdf_viewer", p.number, 0)
				p.allowed = false
			}
		}
	case "Page.navigatedWithinDocument":
		if p == nil {
			return
		}
		var v struct{ FrameID, URL string }
		if json.Unmarshal(m.Params, &v) == nil && v.FrameID == p.frame {
			p.allowed = allowedURL(v.URL, s.hosts)
			s.recorder.ClearCandidates(p.number)
		}
	case "Runtime.executionContextCreated":
		if p == nil {
			return
		}
		var v struct {
			Context struct {
				ID      int
				Name    string
				AuxData struct{ FrameID string }
			}
		}
		if json.Unmarshal(m.Params, &v) == nil && v.Context.Name == "HomeBillsResearch" && v.Context.AuxData.FrameID != "" {
			if p.contexts == nil {
				p.contexts = map[int]string{}
			}
			if len(p.contexts) < 128 {
				p.contexts[v.Context.ID] = v.Context.AuxData.FrameID
			}
		}
	case "Runtime.executionContextDestroyed":
		if p == nil {
			return
		}
		var v struct{ ExecutionContextID int }
		if json.Unmarshal(m.Params, &v) == nil {
			delete(p.contexts, v.ExecutionContextID)
		}
	case "Runtime.executionContextsCleared":
		if p != nil {
			p.contexts = map[int]string{}
		}
	case "Runtime.bindingCalled":
		if p == nil || !p.allowed {
			return
		}
		var v struct {
			Name, Payload      string
			ExecutionContextID int
		}
		if json.Unmarshal(m.Params, &v) == nil && v.Name == "hbResearchEmit" && p.frame != "" && p.contexts[v.ExecutionContextID] == p.frame {
			s.recorder.Accept(p.number, v.Payload)
		}
	case "Browser.downloadWillBegin":
		var v struct{ GUID, FrameID, SuggestedFilename, URL string }
		if json.Unmarshal(m.Params, &v) != nil {
			return
		}
		for _, p := range s.pages {
			if p.allowed && p.frames[v.FrameID] && (v.URL == "" || trustedURL(v.URL, s.hosts)) {
				s.recorder.BeginDownload(v.GUID, p.number, strings.HasSuffix(strings.ToLower(v.SuggestedFilename), ".pdf"))
				return
			}
		}
		if v.URL != "" && trustedURL(v.URL, s.hosts) {
			s.recorder.BeginDownload(v.GUID, 0, strings.HasSuffix(strings.ToLower(v.SuggestedFilename), ".pdf"))
		}
	case "Browser.downloadProgress":
		var v struct{ GUID, State string }
		if json.Unmarshal(m.Params, &v) == nil {
			s.recorder.EndDownload(v.GUID, v.State)
		}
	case "Target.detachedFromTarget":
		var v struct{ SessionID string }
		if json.Unmarshal(m.Params, &v) == nil {
			if p := s.pages[v.SessionID]; p != nil {
				s.recorder.ClearCandidates(p.number)
			}
			delete(s.pages, v.SessionID)
			for t, sid := range s.targets {
				if sid == v.SessionID {
					delete(s.targets, t)
				}
			}
		}
	}
}

// Capture is observation only. It never clicks, types, navigates, requests provider APIs,
// enables Network/Storage, retrieves HTML, or reads browser files.
func (c *Client) Capture(ctx context.Context, hosts []string, r *Recorder) error {
	s := &capture{pages: map[string]*page{}, targets: map[string]string{}, hosts: hosts, recorder: r, tracked: map[string]int{}, kinds: map[string]string{}, openers: map[string]int{}}
	c.mu.Lock()
	c.handler = s.event
	c.capture = s
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.handler = nil; c.capture = nil; c.mu.Unlock() }()
	// Default browser download behavior; only event metadata is observed.
	if err := c.call(ctx, "", "Browser.setDownloadBehavior", map[string]any{"behavior": "default", "eventsEnabled": true}, nil); err != nil {
		return err
	}
	_ = c.call(ctx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil)
	tick := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
	for {
		var result struct {
			TargetInfos []targetInfo
		}
		if err := c.call(ctx, "", "Target.getTargets", nil, &result); err != nil {
			return err
		}
		for _, t := range result.TargetInfos {
			s.mu.Lock()
			n := s.track(t)
			_, exists := s.targets[t.TargetID]
			limit := n == 0 || !trustedURL(t.URL, hosts)
			s.mu.Unlock()
			if exists || limit {
				continue
			}
			var attached struct{ SessionID string }
			if err := c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": t.TargetID, "flatten": true}, &attached); err != nil {
				continue
			}
			if attached.SessionID == "" {
				continue
			}
			sid := attached.SessionID
			s.mu.Lock()
			p := &page{number: n, frames: map[string]bool{}}
			s.pages[sid] = p
			s.targets[t.TargetID] = sid
			s.mu.Unlock()
			if err := c.call(ctx, sid, "Page.enable", nil, nil); err != nil {
				s.mu.Lock()
				delete(s.pages, sid)
				delete(s.targets, t.TargetID)
				s.mu.Unlock()
				_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": sid}, nil)
				continue
			}
			var tree struct {
				FrameTree frameTree
			}
			if err := c.call(ctx, sid, "Page.getFrameTree", nil, &tree); err != nil {
				s.mu.Lock()
				delete(s.pages, sid)
				delete(s.targets, t.TargetID)
				s.mu.Unlock()
				_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": sid}, nil)
				continue
			}
			s.mu.Lock()
			p.frame = tree.FrameTree.Frame.ID
			frames(tree.FrameTree, p.frames)
			p.allowed = allowedURL(tree.FrameTree.Frame.URL, hosts)
			if trustedURL(tree.FrameTree.Frame.URL, hosts) && tree.FrameTree.Frame.MimeType == "application/pdf" {
				r.Tab("pdf_viewer", p.number, 0)
				p.allowed = false
			}
			s.mu.Unlock()
			if err := c.call(ctx, sid, "Runtime.enable", nil, nil); err != nil {
				s.mu.Lock()
				delete(s.pages, sid)
				delete(s.targets, t.TargetID)
				s.mu.Unlock()
				_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": sid}, nil)
				continue
			}
			if err := c.call(ctx, sid, "Runtime.addBinding", map[string]any{"name": "hbResearchEmit", "executionContextName": "HomeBillsResearch"}, nil); err != nil {
				s.mu.Lock()
				delete(s.pages, sid)
				delete(s.targets, t.TargetID)
				s.mu.Unlock()
				_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": sid}, nil)
				continue
			}
			if err := c.call(ctx, sid, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script(hosts), "worldName": "HomeBillsResearch", "runImmediately": true}, nil); err != nil {
				s.mu.Lock()
				delete(s.pages, sid)
				delete(s.targets, t.TargetID)
				s.mu.Unlock()
				_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": sid}, nil)
				continue
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.done:
			return errors.New("CDP closed")
		case <-tick.C:
		}
	}
}

// Guide brings a known tab forward and highlights a revalidated element; never clicks.
func (c *Client) Guide(ctx context.Context, candidate Candidate) error {
	c.mu.Lock()
	s := c.capture
	c.mu.Unlock()
	if s == nil {
		return errors.New("Запись не активна.")
	}
	s.mu.Lock()
	sid := ""
	cid := 0
	for id, p := range s.pages {
		if p.number == candidate.Page && p.allowed {
			for k, f := range p.contexts {
				if f == p.frame {
					sid = id
					cid = k
					break
				}
			}
		}
	}
	s.mu.Unlock()
	if cid == 0 || !s.recorder.Guide(candidate) {
		return errors.New("Элемент уже изменился. Обновите список.")
	}
	if err := c.call(ctx, sid, "Page.bringToFront", nil, nil); err != nil {
		return err
	}
	a, _ := json.Marshal(candidate.Selector)
	b, _ := json.Marshal(candidate.Label)
	var res struct{ Result struct{ Value bool } }
	if err := c.call(ctx, sid, "Runtime.evaluate", map[string]any{"expression": "globalThis.__hbGuide(" + string(a) + "," + string(b) + ")", "contextId": cid, "returnByValue": true}, &res); err != nil || !res.Result.Value {
		return errors.New("Элемент недоступен. Выберите его вручную.")
	}
	return nil
}
