// Package connections manages local browser profiles, not provider APIs.
package connections

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Provider struct {
	Code string `json:"code"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

var providers = []Provider{
	{"residentid", "Resident ID", "https://my.residentid.ru"},
	{"epd47", "ЕИРЦ ЛО", "https://lk.epd47.ru"},
	{"rtk", "РТК СПб", "https://lk.rtk.spb.ru"},
	{"rks", "РКС-энерго", "https://lk.rks-energo.ru"},
}

type State struct {
	Provider
	ProfileExists bool   `json:"profileExists"`
	Status        string `json:"status"`
	LastOpened    string `json:"lastOpened"`
	MarkedAt      string `json:"markedAt"`
}
type metadata struct {
	LastOpened string `json:"lastOpened"`
	MarkedAt   string `json:"markedAt"`
	Status     string `json:"status"`
}
type platform interface {
	protectDir(string) error
	checkPath(string) error
	lock(string) (func(), error)
	browser() (string, error)
	launch(string, string, string) error
	removeProfile(string) error
}
type Manager struct {
	researchFields
	mu       sync.Mutex
	root     string
	platform platform
	now      func() time.Time
}

func newManager(root string, p platform) *Manager {
	return &Manager{root: root, platform: p, now: time.Now}
}
func (m *Manager) begin() (func(), error) {
	m.mu.Lock()
	if m.root == "" || !filepath.IsAbs(m.root) || m.platform == nil {
		m.mu.Unlock()
		return nil, errors.New("Локальная папка профилей недоступна.")
	}
	if err := m.platform.protectDir(m.root); err != nil {
		m.mu.Unlock()
		return nil, errors.New("Не удалось защитить локальную папку профилей.")
	}
	unlock, err := m.platform.lock(m.root)
	if err != nil {
		m.mu.Unlock()
		return nil, errors.New("Профили заняты или недоступны. Повторите позже.")
	}
	return func() { unlock(); m.mu.Unlock() }, nil
}
func find(code string) (Provider, error) {
	for _, p := range providers {
		if p.Code == code {
			return p, nil
		}
	}
	return Provider{}, errors.New("Неизвестный поставщик.")
}
func (m *Manager) paths(p Provider) (string, string, string) {
	dir := filepath.Join(m.root, p.Code)
	return dir, filepath.Join(dir, "browser"), filepath.Join(dir, "connection.json")
}
func (m *Manager) read(p Provider) (State, error) {
	s := State{Provider: p, Status: "not_created"}
	dir, browser, meta := m.paths(p)
	for _, path := range []string{dir, browser, meta} {
		if err := m.platform.checkPath(path); err != nil && !os.IsNotExist(err) {
			return s, err
		}
	}
	info, err := os.Stat(browser)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.IsDir() {
		return s, errors.New("invalid profile")
	}
	s.ProfileExists = true
	s.Status = "unverified"
	info, err = os.Stat(meta)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return s, errors.New("invalid metadata")
	}
	data, err := os.ReadFile(meta)
	if err != nil {
		return s, err
	}
	var md metadata
	if err = json.Unmarshal(data, &md); err != nil {
		return s, err
	}
	s.LastOpened = md.LastOpened
	s.MarkedAt = md.MarkedAt
	if md.Status == "manual" || md.Status == "reauth" {
		s.Status = md.Status
	}
	return s, nil
}
func (m *Manager) write(p Provider, md metadata) error {
	dir, _, meta := m.paths(p)
	if err := m.platform.checkPath(meta); err != nil && !os.IsNotExist(err) {
		return err
	}
	data, err := json.Marshal(md)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".connection-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), meta)
}
func (m *Manager) stamp() string { return m.now().UTC().Format(time.RFC3339) }
func (m *Manager) List() ([]State, error) {
	done, err := m.begin()
	if err != nil {
		return nil, err
	}
	defer done()
	result := make([]State, 0, len(providers))
	for _, p := range providers {
		s, e := m.read(p)
		if e != nil {
			s = State{Provider: p, Status: "error"}
		}
		result = append(result, s)
	}
	return result, nil
}

// Open launches the fixed official portal with its own profile. No authentication is inferred.
func (m *Manager) Open(code string) error {
	p, err := find(code)
	if err != nil {
		return err
	}
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	exe, err := m.platform.browser()
	if err != nil {
		return err
	}
	s, err := m.read(p)
	if err != nil {
		return errors.New("Профиль недоступен. Проверьте его или удалите локально.")
	}
	dir, browser, _ := m.paths(p)
	for _, path := range []string{dir, browser} {
		if err = m.platform.protectDir(path); err != nil {
			return errors.New("Не удалось защитить профиль поставщика.")
		}
	}
	if err = m.platform.launch(exe, browser, p.URL); err != nil {
		return errors.New("Не удалось открыть Microsoft Edge.")
	}
	// Launch success means only a process started, not that navigation or sign-in worked.
	if err = m.write(p, metadata{LastOpened: m.stamp(), MarkedAt: s.MarkedAt, Status: s.Status}); err != nil {
		return errors.New("Браузер открыт, но не удалось записать локальный статус.")
	}
	return nil
}
func (m *Manager) Mark(code string, signedIn bool) error {
	p, err := find(code)
	if err != nil {
		return err
	}
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	s, err := m.read(p)
	if err != nil || !s.ProfileExists || s.LastOpened == "" {
		return errors.New("Сначала откройте кабинет в браузере.")
	}
	status := "reauth"
	if signedIn {
		status = "manual"
	}
	if err = m.write(p, metadata{LastOpened: s.LastOpened, MarkedAt: m.stamp(), Status: status}); err != nil {
		return errors.New("Не удалось сохранить статус.")
	}
	return nil
}
func (m *Manager) Forget(code, confirmation string) error {
	p, err := find(code)
	if err != nil {
		return err
	}
	if confirmation != "УДАЛИТЬ" {
		return errors.New("Введите УДАЛИТЬ для подтверждения.")
	}
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	dir, _, _ := m.paths(p)
	if err = m.platform.checkPath(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return errors.New("Небезопасный путь профиля. Удаление отменено.")
	}
	return m.platform.removeProfile(dir)
}
func edgeArgs(profile, url string) []string {
	return []string{"--user-data-dir=" + profile, "--new-window", url}
}
