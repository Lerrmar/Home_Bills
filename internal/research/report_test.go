package research

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestClosedReportVocabulary(t *testing.T) {
	r := NewRecorder("residentid")
	r.Accept(1, `{"kind":"snapshot","route":"accounts","url":"https://example.test/?token=PRIVATE","nodes":[{"selector":"html:nth-of-type(1) > body:nth-of-type(1) > button:nth-of-type(2)","tag":"button","label":"download","role":"button","text":"PRIVATE"},{"selector":"#account-PRIVATE","tag":"div"},{"selector":"div:nth-of-type(1)","tag":"div","role":"PRIVATE","label":"PRIVATE"}]}`)
	r.Accept(1, `{"kind":"click","route":"PRIVATE","node":{"selector":"button:nth-of-type(1)","tag":"button","label":"PRIVATE","value":"PRIVATE"}}`)
	r.Accept(1, `{"kind":"input","value":"PRIVATE"}`)
	r.Accept(1, `{"kind":"click","node":{"selector":"[data-id='PRIVATE']","tag":"input"}}`)
	r.BeginDownload("PRIVATE", 1, true)
	r.EndDownload("PRIVATE", "completed")
	var result Report
	if err := json.Unmarshal([]byte(r.JSON()), &result); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.JSON(), "PRIVATE") || len(result.Events) != 4 || len(result.Events[0].Nodes) != 2 {
		t.Fatal("redaction or event count failed")
	}
	if result.Events[1].Route != "other" || result.Events[1].Node.Label != "" || result.Events[3].Kind != "download_completed" {
		t.Fatal(result)
	}
}
func TestBoundsAndConcurrency(t *testing.T) {
	r := NewRecorder("private")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				r.Accept(1, `{"kind":"navigation","route":"home"}`)
				_ = r.JSON()
			}
		}()
	}
	wg.Wait()
	var result Report
	_ = json.Unmarshal([]byte(r.JSON()), &result)
	if len(result.Events) != MaxEvents || !result.Truncated || result.Provider != "unknown" {
		t.Fatal("limits not enforced")
	}
	for i, e := range result.Events {
		if e.Sequence != i+1 {
			t.Fatal("sequence")
		}
	}
}
func TestEndpointAndOrigins(t *testing.T) {
	endpoint, err := Endpoint("54321\n/devtools/browser/12345678-1234-1234-1234-123456789abc\n")
	if err != nil || !validEndpoint(endpoint) {
		t.Fatal(endpoint, err)
	}
	for _, s := range []string{"0\n/devtools/browser/1234567890123456", "12345\n/evil", "12345\n/devtools/browser/1234567890123456?secret", "12345\n/devtools/browser/1234567890123456\nextra"} {
		if _, e := Endpoint(s); e == nil {
			t.Fatal("accepted invalid marker")
		}
	}
	for _, s := range []string{"ws://evil.test:12345/devtools/browser/1234567890123456", "ws://127.0.0.1:12345/devtools/page/1234567890123456", "ws://127.0.0.1:12345/devtools/browser/1234567890123456?x", "ws://user@127.0.0.1:12345/devtools/browser/1234567890123456"} {
		if validEndpoint(s) {
			t.Fatal("accepted unsafe endpoint")
		}
	}
	hosts := []string{"my.residentid.ru"}
	if !allowedURL("https://my.residentid.ru/path?secret=1", hosts) {
		t.Fatal("valid origin rejected")
	}
	for _, s := range []string{"http://my.residentid.ru", "https://my.residentid.ru.evil.test", "https://my.residentid.ru:443", "https://user@my.residentid.ru", "https://residentid.ru"} {
		if allowedURL(s, hosts) {
			t.Fatal("invalid origin accepted")
		}
	}
}
