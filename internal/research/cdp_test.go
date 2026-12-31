package research

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCDPObservationClosedCommands(t *testing.T) {
	allowed := set("Browser.setDownloadBehavior", "Target.setDiscoverTargets", "Target.getTargets", "Target.attachToTarget", "Page.enable", "Page.getFrameTree", "Runtime.enable", "Runtime.addBinding", "Page.addScriptToEvaluateOnNewDocument")
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		ws, e := (&websocket.Upgrader{}).Upgrade(w, q, nil)
		if e != nil {
			return
		}
		defer ws.Close()
		for {
			var req struct {
				ID        int
				Method    string
				SessionID string
				Params    json.RawMessage
			}
			if ws.ReadJSON(&req) != nil {
				return
			}
			if !allowed[req.Method] {
				t.Errorf("unexpected command %s", req.Method)
				return
			}
			var reply any = map[string]any{}
			switch req.Method {
			case "Target.getTargets":
				reply = map[string]any{"targetInfos": []any{map[string]any{"targetId": "good", "type": "page", "url": "https://my.residentid.ru/accounts?secret=PRIVATE"}, map[string]any{"targetId": "bad", "type": "page", "url": "https://evil.test/"}}}
			case "Target.attachToTarget":
				if !strings.Contains(string(req.Params), "good") {
					t.Error("wrong target")
					return
				}
				reply = map[string]any{"sessionId": "session"}
			case "Page.getFrameTree":
				reply = map[string]any{"frameTree": map[string]any{"frame": map[string]any{"id": "frame", "url": "https://my.residentid.ru/accounts"}}}
			}
			if ws.WriteJSON(map[string]any{"id": req.ID, "result": reply}) != nil {
				return
			}
			if req.Method == "Page.addScriptToEvaluateOnNewDocument" {
				send := func(method, sid string, p any) {
					_ = ws.WriteJSON(map[string]any{"method": method, "sessionId": sid, "params": p})
				}
				send("Runtime.executionContextCreated", "session", map[string]any{"context": map[string]any{"id": 7, "name": "HomeBillsResearch", "auxData": map[string]string{"frameId": "frame"}}})
				send("Runtime.bindingCalled", "session", map[string]any{"executionContextId": 7, "name": "hbResearchEmit", "payload": `{"kind":"click","node":{"selector":"button:nth-of-type(1)","tag":"button","label":"download","text":"PRIVATE"}}`})
				send("Browser.downloadWillBegin", "", map[string]string{"guid": "PRIVATE", "frameId": "frame", "suggestedFilename": "PRIVATE.pdf", "url": "https://my.residentid.ru/PRIVATE"})
				send("Browser.downloadProgress", "", map[string]string{"guid": "PRIVATE", "state": "completed", "filePath": "PRIVATE"})
				send("Page.frameNavigated", "session", map[string]any{"frame": map[string]string{"id": "frame", "url": "https://evil.test/"}})
				send("Runtime.bindingCalled", "session", map[string]any{"executionContextId": 7, "name": "hbResearchEmit", "payload": `{"kind":"navigation","route":"home"}`})
				close(done)
			}
		}
	}))
	defer server.Close()
	endpoint := strings.Replace(server.URL, "http:", "ws:", 1) + "/devtools/browser/12345678-1234-1234-1234-123456789abc"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Connect(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := NewRecorder("residentid")
	result := make(chan error, 1)
	go func() { result <- c.Capture(ctx, []string{"my.residentid.ru"}, r) }()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("no events")
	}
	deadline := time.Now().Add(time.Second)
	for r.Count() < 4 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-result
	if r.Count() != 4 || strings.Contains(r.JSON(), "PRIVATE") {
		t.Fatal("event isolation failed")
	}
}

func TestTabAndPDFMetadata(t *testing.T) {
	r := NewRecorder("rks")
	s := capture{pages: map[string]*page{}, targets: map[string]string{}, tracked: map[string]int{}, kinds: map[string]string{}, openers: map[string]int{}, hosts: []string{"lk.rks-energo.ru"}, recorder: r}
	s.track(targetInfo{TargetID: "a", Type: "page", URL: "https://lk.rks-energo.ru"})
	r.Accept(1, `{"kind":"navigation","route":"home"}`)
	s.track(targetInfo{TargetID: "b", Type: "page", OpenerID: "a", URL: "blob:https://lk.rks-energo.ru/PRIVATE"})
	s.track(targetInfo{TargetID: "b", Type: "page", OpenerID: "a", URL: "blob:https://lk.rks-energo.ru/PRIVATE"})
	s.pages["s"] = &page{number: 1, allowed: true, frame: "main", frames: map[string]bool{"main": true, "child": true}}
	s.event(message{Method: "Browser.downloadWillBegin", Params: json.RawMessage(`{"guid":"PRIVATE","frameId":"child","url":"blob:https://lk.rks-energo.ru/PRIVATE","suggestedFilename":"PRIVATE.pdf"}`)})
	s.event(message{Method: "Browser.downloadProgress", Params: json.RawMessage(`{"guid":"PRIVATE","state":"completed"}`)})
	s.event(message{Method: "Target.targetDestroyed", Params: json.RawMessage(`{"targetId":"b"}`)})
	var rep Report
	_ = json.Unmarshal([]byte(r.JSON()), &rep)
	if len(rep.Events) != 7 || rep.Events[4].Page != 1 || len(rep.Edges) != 1 || strings.Contains(r.JSON(), "PRIVATE") {
		t.Fatal("tab/pdf capture", rep.Events)
	}
}
