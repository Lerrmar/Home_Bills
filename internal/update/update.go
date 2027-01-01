// Package update performs explicitly requested GitHub release checks only.
// No credentials, local records, or device identifiers are sent.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const endpoint = "https://api.github.com/repos/Lerrmar/Home_Bills/releases/latest"
const releaseBase = "https://github.com/Lerrmar/Home_Bills/releases/download/"
const maxAsset = 100 << 20

var versionRE = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func version(v string) ([3]int, bool) {
	var n [3]int
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return n, true
}
func newer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

type Offer struct {
	Version      string `json:"version"`
	Available    bool   `json:"available"`
	Downloadable bool   `json:"downloadable"`
	Message      string `json:"message"`
	asset        asset
}
type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
	State  string `json:"state"`
}
type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

func Client() *http.Client {
	return &http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" {
			return errors.New("Небезопасное перенаправление")
		}
		host := req.URL.Hostname()
		if len(via) > 0 && via[0].URL.Hostname() == "api.github.com" {
			return errors.New("Перенаправление API отклонено")
		}
		if host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com" {
			return errors.New("Неизвестный сервер загрузки")
		}
		return nil
	}}
}
func request(ctx context.Context, c *http.Client, target string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "HomeBills")
	r.Header.Set("Accept", "application/vnd.github+json")
	return c.Do(r)
}
func Check(ctx context.Context, c *http.Client, current string) (Offer, error) {
	now, ok := version(current)
	if !ok {
		return Offer{}, errors.New("Неизвестная текущая версия")
	}
	r, e := request(ctx, c, endpoint)
	if e != nil {
		return Offer{}, errors.New("GitHub недоступен. Локальные функции работают без сети")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return Offer{}, errors.New("Публичный релиз пока отсутствует или недоступен")
	}
	if r.StatusCode != 200 {
		return Offer{}, fmt.Errorf("Не удалось проверить релиз GitHub (HTTP %d)", r.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return Offer{}, errors.New("Ответ GitHub слишком большой или неполный")
	}
	var rel release
	if json.Unmarshal(raw, &rel) != nil {
		return Offer{}, errors.New("Некорректный ответ GitHub")
	}
	v, ok := version(rel.Tag)
	if !ok || rel.Draft || rel.Prerelease {
		return Offer{}, errors.New("Нет подходящего опубликованного релиза")
	}
	result := Offer{Version: strings.TrimPrefix(rel.Tag, "v"), Available: newer(v, now), Message: "Установлена актуальная версия."}
	if !result.Available {
		return result, nil
	}
	result.Message = "Новая версия доступна, но проверяемый установщик пока не опубликован."
	name := "HomeBills-" + result.Version + "-setup-win64.exe"
	for _, a := range rel.Assets {
		if a.Name != name || a.State != "uploaded" || a.Size <= 0 || a.Size > maxAsset || a.URL != releaseBase+rel.Tag+"/"+name {
			continue
		}
		d, e := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
		if !strings.HasPrefix(a.Digest, "sha256:") || e != nil || len(d) != 32 {
			continue
		}
		if result.Downloadable {
			return Offer{}, errors.New("Неоднозначный установщик")
		}
		result.Downloadable = true
		result.asset = a
		result.Message = "Доступен установщик с SHA-256. Перед сохранением будет создана резервная копия."
	}
	return result, nil
}
func (o Offer) Filename() string { return o.asset.Name }

// Download writes only the exact asset validated by Check; caller owns a new file
// and removes it on ANY failure. It never executes a downloaded file.
func Download(ctx context.Context, c *http.Client, o Offer, w io.Writer) error {
	a := o.asset
	if !o.Downloadable || a.Name == "" || a.Size <= 0 || a.Size > maxAsset {
		return errors.New("Сначала проверьте наличие обновления")
	}
	u, e := url.Parse(a.URL)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return errors.New("Неверный адрес релиза")
	}
	r, e := request(ctx, c, a.URL)
	if e != nil {
		return errors.New("Не удалось скачать установщик")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New("Установщик недоступен")
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(w, h), io.LimitReader(r.Body, a.Size+1))
	if e != nil || n != a.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != strings.ToLower(a.Digest) {
		return errors.New("Проверка SHA-256 или размера не пройдена. Файл не сохранён")
	}
	return nil
}
