// Package update performs explicitly requested GitHub release checks only.
// No credentials, local records, or device identifiers are sent.
package update

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

var versionRE = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(?:\.(0|[1-9][0-9]{0,4}))?$`)

func version(v string) ([4]int, bool) {
	var n [4]int
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		if m[i+1] == "" {
			continue
		}
		n[i], _ = strconv.Atoi(m[i+1])
		if n[i] > 65535 {
			return [4]int{}, false
		}
	}
	return n, true
}
func newer(a, b [4]int) bool {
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
	Size         int64  `json:"size"`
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

var errRedirect = errors.New("redirect rejected")

func Client() *http.Client {
	return &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" {
			return errRedirect
		}
		host := req.URL.Hostname()
		if len(via) > 0 && via[0].URL.Hostname() == "api.github.com" {
			return errRedirect
		}
		if host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com" {
			return errRedirect
		}
		return nil
	}}
}
func request(ctx context.Context, c *http.Client, target, accept string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "HomeBills")
	r.Header.Set("Accept", accept)
	return c.Do(r)
}

// Only return fixed, privacy-safe diagnostics, never the underlying URL,
// proxy address, certificate subject, or arbitrary response body.
func connectionError(err error) error {
	var dns *net.DNSError
	var netErr net.Error
	var cert *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	switch {
	case errors.Is(err, context.Canceled):
		return errors.New("Операция отменена")
	case errors.Is(err, errRedirect):
		return errors.New("GitHub перенаправил запрос на недопустимый адрес. Загрузка остановлена.")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("GitHub не ответил вовремя. Проверьте интернет и повторите проверку.")
	case errors.As(err, &dns):
		return errors.New("Не удалось разрешить адрес GitHub (DNS). Проверьте сетевое подключение.")
	case errors.As(err, &cert) || errors.As(err, &authority) || errors.As(err, &invalid) || errors.As(err, &hostname):
		return errors.New("Не удалось проверить TLS-сертификат GitHub. Проверьте дату Windows и настройки сети; защита не отключена.")
	case errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("Истекло время подключения к GitHub.")
	default:
		return errors.New("Нет подключения к GitHub. Проверьте интернет, прокси или ограничения сети. Локальные функции работают.")
	}
}
func Check(ctx context.Context, c *http.Client, current string) (Offer, error) {
	now, ok := version(current)
	if !ok {
		return Offer{}, errors.New("Неизвестная текущая версия")
	}
	r, e := request(ctx, c, endpoint, "application/vnd.github+json")
	if e != nil {
		return Offer{}, connectionError(e)
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return Offer{}, errors.New("GitHub ответил HTTP 404: публичный релиз отсутствует или репозиторий закрыт. В закрытом репозитории скачайте установщик вручную после входа в GitHub.")
	}
	if r.StatusCode == 403 || r.StatusCode == 429 {
		return Offer{}, fmt.Errorf("GitHub ограничил запрос (HTTP %d). Попробуйте позже; локальные функции работают.", r.StatusCode)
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
		result.Size = a.Size
		result.Message = "Доступен установщик с SHA-256. Перед сохранением будет создана резервная копия."
	}
	return result, nil
}
func (o Offer) Filename() string { return o.asset.Name }

// Download writes only the exact asset validated by Check; caller owns a new file
// and removes it on ANY failure. It never executes a downloaded file.
func Download(ctx context.Context, c *http.Client, o Offer, w io.Writer) error {
	return DownloadProgress(ctx, c, o, w, nil)
}

// DownloadProgress reports successfully written bytes, never estimated bytes.
func DownloadProgress(ctx context.Context, c *http.Client, o Offer, w io.Writer, progress func(int64)) error {
	a := o.asset
	if !o.Downloadable || a.Name == "" || a.Size <= 0 || a.Size > maxAsset {
		return errors.New("Сначала проверьте наличие обновления")
	}
	u, e := url.Parse(a.URL)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return errors.New("Неверный адрес релиза")
	}
	r, e := request(ctx, c, a.URL, "application/octet-stream")
	if e != nil {
		return connectionError(e)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("Сервер загрузки ответил HTTP %d. Повторите попытку.", r.StatusCode)
	}
	if r.ContentLength > 0 && r.ContentLength != a.Size {
		return errors.New("Размер ответа не совпадает с опубликованным размером")
	}
	h := sha256.New()
	var n int64
	buf := make([]byte, 128<<10)
	body := io.LimitReader(r.Body, a.Size+1)
	for {
		if err := ctx.Err(); err != nil {
			return connectionError(err)
		}
		k, readErr := body.Read(buf)
		if k > 0 {
			m, err := w.Write(buf[:k])
			if err != nil || m != k {
				return errors.New("Не удалось записать установщик на диск. Проверьте свободное место и права доступа.")
			}
			h.Write(buf[:k])
			n += int64(k)
			if progress != nil {
				progress(n)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return connectionError(ctx.Err())
			}
			return errors.New("Соединение прервалось при скачивании. Повторите попытку.")
		}
	}
	if n != a.Size {
		return errors.New("Размер установщика не совпадает. Файл не сохранён")
	}
	if "sha256:"+hex.EncodeToString(h.Sum(nil)) != strings.ToLower(a.Digest) {
		return errors.New("Проверка SHA-256 не пройдена. Файл не сохранён")
	}
	return nil
}

// Verify validates local bytes again before the user explicitly starts setup.
func Verify(o Offer, r io.Reader) error {
	if !o.Downloadable || o.asset.Size <= 0 || o.asset.Size > maxAsset {
		return errors.New("Нет проверенного релиза")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, o.asset.Size+1))
	if err != nil || n != o.asset.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != strings.ToLower(o.asset.Digest) {
		return errors.New("Установщик изменён или повреждён. Скачайте его снова.")
	}
	return nil
}
