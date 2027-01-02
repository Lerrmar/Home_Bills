package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}
func fixture(tag, name, target, digest, state string, size int, draft, pre bool) string {
	return fmt.Sprintf(`{"tag_name":%q,"draft":%v,"prerelease":%v,"assets":[{"name":%q,"browser_download_url":%q,"digest":%q,"size":%d,"state":%q}]}`, tag, draft, pre, name, target, digest, size, state)
}
func TestReleaseChecks(t *testing.T) {
	data := "synthetic installer bytes"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	name := "HomeBills-0.9.14-setup-win64.exe"
	target := releaseBase + "v0.9.14/" + name
	cases := []struct {
		name, tag, asset, url, digest, state string
		size                                 int
		draft, pre, available, download, err bool
	}{
		{"valid", "v0.9.14", name, target, digest, "uploaded", len(data), false, false, true, true, false},
		{"older", "v0.9.9", name, target, digest, "uploaded", len(data), false, false, false, false, false},
		{"equal", "0.9.13", name, target, digest, "uploaded", len(data), false, false, false, false, false},
		{"no digest", "v0.9.14", name, target, "", "uploaded", len(data), false, false, true, false, false},
		{"other host", "v0.9.14", name, "https://example.invalid/a", digest, "uploaded", len(data), false, false, true, false, false},
		{"wrong size", "v0.9.14", name, target, digest, "uploaded", maxAsset + 1, false, false, true, false, false},
		{"prerelease", "v0.9.14", name, target, digest, "uploaded", len(data), false, true, false, false, true},
		{"draft", "v0.9.14", name, target, digest, "uploaded", len(data), true, false, false, false, true},
		{"bad tag", "v0.9.14-rc1", name, target, digest, "uploaded", len(data), false, false, false, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != endpoint || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected request")
				}
				return response(200, fixture(c.tag, c.asset, c.url, c.digest, c.state, c.size, c.draft, c.pre)), nil
			})}
			o, e := Check(context.Background(), client, "0.9.13")
			if (e != nil) != c.err || o.Available != c.available || o.Downloadable != c.download {
				t.Fatal(o, e)
			}
		})
	}
	for _, code := range []int{404, 403, 500} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) { return response(code, ""), nil })}
		if _, e := Check(context.Background(), client, "0.9.13"); e == nil {
			t.Fatal(code)
		}
	}
}
func TestDownloadIntegrity(t *testing.T) {
	data := "synthetic executable"
	a := asset{Name: "HomeBills-0.9.14-setup-win64.exe", URL: releaseBase + "v0.9.14/HomeBills-0.9.14-setup-win64.exe", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data))), Size: int64(len(data))}
	o := Offer{Downloadable: true, asset: a}
	for _, candidate := range []string{data, "corruption content!", data + "x", "short"} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) { return response(200, candidate), nil })}
		var b bytes.Buffer
		e := Download(context.Background(), client, o, &b)
		if (e == nil) != (candidate == data) {
			t.Fatal(candidate, e)
		}
	}
	if e := Download(context.Background(), Client(), Offer{}, io.Discard); e == nil {
		t.Fatal("unchecked offer")
	}
}
func TestRedirectPolicy(t *testing.T) {
	c := Client()
	api, _ := http.NewRequest("GET", endpoint, nil)
	asset, _ := http.NewRequest("GET", releaseBase+"v0.9.14/a.exe", nil)
	for _, x := range []string{"http://release-assets.githubusercontent.com/a", "https://evil.invalid/a", "https://x@release-assets.githubusercontent.com/a", "https://release-assets.githubusercontent.com:8443/a"} {
		r, _ := http.NewRequest("GET", x, nil)
		if c.CheckRedirect(r, []*http.Request{asset}) == nil {
			t.Fatal(x)
		}
	}
	r, _ := http.NewRequest("GET", "https://release-assets.githubusercontent.com/a", nil)
	if c.CheckRedirect(r, []*http.Request{asset}) != nil || c.CheckRedirect(r, []*http.Request{api}) == nil {
		t.Fatal("redirect policy")
	}
}

func TestVersionCompatibility(t *testing.T) {
	for _, tc := range []struct {
		current, candidate string
		ok, available      bool
	}{
		{"0.9.13", "v0.9.13.1", true, true},
		{"0.9.13.1", "v0.9.13", true, false},
		{"0.9.13.1", "v0.9.14", true, true},
		{"0.9.14.2", "v0.9.15", true, true},
		{"0.9.15", "v0.9.14.2", true, false},
		{"0.9.15", "v0.9.15", true, false},
		{"0.9.15", "v0.9.16", true, true},
		{"0.9.16", "v0.9.15", true, false},
		{"0.9.16", "v0.9.16", true, false},
		{"0.9.16", "v1.0.0", true, true},
		{"1.0.0", "v0.9.16", true, false},
		{"1.0.0", "v1.0.0", true, false},
		{"1.0.0", "v1.0.1", true, true},
		{"1.0.1", "v1.0.0", true, false},
		{"1.0.1", "v1.0.1", true, false},
		{"0.9.13", "v0.9.13.0", true, false},
		{"0.9.13", "v0.9.13.01", false, false},
		{"0.9.13", "v0.9.13.65536", false, false},
		{"0.9.13", "v0.9.13.1.1", false, false},
		{"0.9.13", "v0.9.13.1-rc1", false, false},
	} {
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			return response(200, fixture(tc.candidate, "", "", "", "", 0, false, false)), nil
		})}
		o, e := Check(context.Background(), c, tc.current)
		if (e == nil) != tc.ok || o.Available != tc.available {
			t.Fatalf("%+v: %+v %v", tc, o, e)
		}
	}
}
func TestPrivacySafeDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		err      error
		expected string
	}{
		{context.DeadlineExceeded, "вовремя"},
		{&net.DNSError{Name: "private-proxy.example", Err: "secret"}, "DNS"},
		{x509.UnknownAuthorityError{}, "TLS"},
		{errors.New("secret-private-proxy"), "Нет подключения"},
	} {
		c := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return nil, tc.err })}
		_, e := Check(context.Background(), c, "0.9.13")
		if e == nil || !strings.Contains(e.Error(), tc.expected) || strings.Contains(e.Error(), "secret") || strings.Contains(e.Error(), "private-proxy") {
			t.Fatal(e)
		}
	}
	c := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return response(404, "private payload"), nil })}
	_, e := Check(context.Background(), c, "0.9.13")
	if e == nil || !strings.Contains(e.Error(), "HTTP 404") || !strings.Contains(e.Error(), "закрыт") || strings.Contains(e.Error(), "private payload") {
		t.Fatal(e)
	}
}

func TestFourComponentAsset(t *testing.T) {
	data := "synthetic release installer"
	name := "HomeBills-0.9.13.1-setup-win64.exe"
	target := releaseBase + "v0.9.13.1/" + name
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credential")
		}
		switch r.URL.String() {
		case endpoint:
			return response(200, fixture("v0.9.13.1", name, target, digest, "uploaded", len(data), false, false)), nil
		case target:
			return response(200, data), nil
		default:
			t.Fatal("unexpected URL")
			return nil, nil
		}
	})}
	o, e := Check(context.Background(), c, "0.9.13")
	if e != nil || !o.Downloadable || o.Filename() != name {
		t.Fatal(o, e)
	}
	var b bytes.Buffer
	if e = Download(context.Background(), c, o, &b); e != nil || b.String() != data {
		t.Fatal(e)
	}
}

func TestThreeComponentUpgradeFromBothReleasedClients(t *testing.T) {
	data := "synthetic release installer"
	name := "HomeBills-0.9.14-setup-win64.exe"
	target := releaseBase + "v0.9.14/" + name
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	for _, current := range []string{"0.9.13", "0.9.13.1", "0.9.14"} {
		t.Run(current, func(t *testing.T) {
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Fatal("unexpected credential")
				}
				switch r.URL.String() {
				case endpoint:
					return response(200, fixture("v0.9.14", name, target, digest, "uploaded", len(data), false, false)), nil
				case target:
					return response(200, data), nil
				default:
					t.Fatal("unexpected URL")
					return nil, nil
				}
			})}
			o, e := Check(context.Background(), client, current)
			if e != nil || o.Available != (current != "0.9.14") || o.Downloadable != o.Available {
				t.Fatal(o, e)
			}
			if o.Downloadable {
				var b bytes.Buffer
				if e = Download(context.Background(), client, o, &b); e != nil || b.String() != data {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestProgressAndVerify(t *testing.T) {
	data := "synthetic installer"
	o := Offer{Downloadable: true, asset: asset{Name: "a.exe", URL: releaseBase + "v0.9.14/a.exe", Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))}}
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Accept") != "application/octet-stream" || r.Header.Get("Authorization") != "" {
			t.Fatal("incorrect asset headers")
		}
		return response(200, data), nil
	})}
	var b bytes.Buffer
	var last int64
	if e := DownloadProgress(context.Background(), c, o, &b, func(n int64) {
		if n <= last {
			t.Fatal("non-monotonic")
		}
		last = n
	}); e != nil || last != int64(len(data)) {
		t.Fatal(e, last)
	}
	if e := Verify(o, &b); e != nil {
		t.Fatal(e)
	}
	if Verify(o, strings.NewReader("changed")) == nil {
		t.Fatal("modified file accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if DownloadProgress(ctx, c, o, io.Discard, nil) == nil {
		t.Fatal("cancelled download")
	}
}

func TestPublicReleaseDownload(t *testing.T) {
	folder := os.Getenv("HB_TEST_PUBLIC_RELEASE")
	if folder == "" {
		t.Skip("opt-in real public release download")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	current, expected := os.Getenv("HB_TEST_PUBLIC_CURRENT"), os.Getenv("HB_TEST_PUBLIC_EXPECTED")
	old, okOld := version(current)
	next, okNext := version(expected)
	if !okOld || !okNext || !newer(next, old) || strings.HasPrefix(expected, "v") {
		t.Fatal("set HB_TEST_PUBLIC_CURRENT and HB_TEST_PUBLIC_EXPECTED to explicit increasing versions (expected without v)")
	}
	o, e := Check(ctx, Client(), current)
	if e != nil || !o.Downloadable || o.Version != expected {
		t.Fatalf("expected public %s: %s %v", expected, o.Version, e)
	}
	f, e := os.OpenFile(filepath.Join(folder, o.Filename()), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		t.Fatal("create test output")
	}
	defer f.Close()
	var n int64
	if e = DownloadProgress(ctx, Client(), o, f, func(v int64) { n = v }); e != nil || n != o.Size {
		t.Fatalf("download: %v bytes=%d expected=%d", e, n, o.Size)
	}
	if e = f.Sync(); e != nil {
		t.Fatal("sync")
	}
	if _, e = f.Seek(0, 0); e != nil {
		t.Fatal("seek")
	}
	if e = Verify(o, f); e != nil {
		t.Fatal(e)
	}
	t.Logf("Real public release %s, %d bytes, SHA-256 verified", o.Version, n)
}
