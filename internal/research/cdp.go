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
}
type capture struct {
	mu       sync.Mutex
	pages    map[string]*page
	targets  map[string]string
	hosts    []string
	recorder *Recorder
	next     int
}

func (s *capture) event(m message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pages[m.Session]
	switch m.Method {
	case "Page.frameNavigated":
		if p == nil {
			return
		}
		var v struct {
			Frame struct{ ID, ParentID, URL string }
		}
		if json.Unmarshal(m.Params, &v) == nil && v.Frame.ParentID == "" {
			p.frame = v.Frame.ID
			p.allowed = allowedURL(v.Frame.URL, s.hosts)
		}
	case "Page.navigatedWithinDocument":
		if p == nil {
			return
		}
		var v struct{ FrameID, URL string }
		if json.Unmarshal(m.Params, &v) == nil && v.FrameID == p.frame {
			p.allowed = allowedURL(v.URL, s.hosts)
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
		var v struct{ GUID, FrameID, SuggestedFilename string }
		if json.Unmarshal(m.Params, &v) != nil {
			return
		}
		for _, p := range s.pages {
			if p.allowed && p.frame != "" && p.frame == v.FrameID {
				s.recorder.BeginDownload(v.GUID, p.number, strings.HasSuffix(strings.ToLower(v.SuggestedFilename), ".pdf"))
				break
			}
		}
	case "Browser.downloadProgress":
		var v struct{ GUID, State string }
		if json.Unmarshal(m.Params, &v) == nil {
			s.recorder.EndDownload(v.GUID, v.State)
		}
	case "Target.detachedFromTarget":
		var v struct{ SessionID string }
		if json.Unmarshal(m.Params, &v) == nil {
			delete(s.pages, v.SessionID)
		}
	}
}

// Capture is observation only. It never clicks, types, navigates, requests provider APIs,
// enables Network/Storage, retrieves HTML, or reads browser files.
func (c *Client) Capture(ctx context.Context, hosts []string, r *Recorder) error {
	s := &capture{pages: map[string]*page{}, targets: map[string]string{}, hosts: hosts, recorder: r}
	c.mu.Lock()
	c.handler = s.event
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.handler = nil; c.mu.Unlock() }()
	// Default browser download behavior; only event metadata is observed.
	if err := c.call(ctx, "", "Browser.setDownloadBehavior", map[string]any{"behavior": "default", "eventsEnabled": true}, nil); err != nil {
		return err
	}
	tick := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
	for {
		var result struct {
			TargetInfos []struct{ TargetID, Type, URL string }
		}
		if err := c.call(ctx, "", "Target.getTargets", nil, &result); err != nil {
			return err
		}
		for _, t := range result.TargetInfos {
			if t.Type != "page" || !allowedURL(t.URL, hosts) {
				continue
			}
			s.mu.Lock()
			_, exists := s.targets[t.TargetID]
			limit := s.next >= 32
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
			s.next++
			p := &page{number: s.next}
			s.pages[sid] = p
			s.targets[t.TargetID] = sid
			s.mu.Unlock()
			if err := c.call(ctx, sid, "Page.enable", nil, nil); err != nil {
				return err
			}
			var tree struct {
				FrameTree struct{ Frame struct{ ID, URL string } }
			}
			if err := c.call(ctx, sid, "Page.getFrameTree", nil, &tree); err != nil {
				return err
			}
			s.mu.Lock()
			p.frame = tree.FrameTree.Frame.ID
			p.allowed = allowedURL(tree.FrameTree.Frame.URL, hosts)
			s.mu.Unlock()
			if err := c.call(ctx, sid, "Runtime.enable", nil, nil); err != nil {
				return err
			}
			if err := c.call(ctx, sid, "Runtime.addBinding", map[string]any{"name": "hbResearchEmit", "executionContextName": "HomeBillsResearch"}, nil); err != nil {
				return err
			}
			if err := c.call(ctx, sid, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script(hosts), "worldName": "HomeBillsResearch", "runImmediately": true}, nil); err != nil {
				return err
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
