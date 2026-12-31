package connections

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakePlatform struct {
	launches                         [][]string
	launchErr, browserErr, removeErr error
}

func (f *fakePlatform) protectDir(path string) error {
	if err := f.checkPath(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	err := os.Mkdir(path, 0700)
	if os.IsExist(err) {
		return nil
	}
	return err
}
func (f *fakePlatform) checkPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("symlink")
	}
	return nil
}
func (f *fakePlatform) lock(string) (func(), error) { return func() {}, nil }
func (f *fakePlatform) browser() (string, error)    { return "edge", f.browserErr }
func (f *fakePlatform) launch(exe, profile, url string) error {
	if f.launchErr != nil {
		return f.launchErr
	}
	f.launches = append(f.launches, append([]string{exe}, edgeArgs(profile, url)...))
	return nil
}
func (f *fakePlatform) removeProfile(path string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	return os.RemoveAll(path)
}
func fixture(t *testing.T) (*Manager, *fakePlatform) {
	t.Helper()
	f := &fakePlatform{}
	m := newManager(filepath.Join(t.TempDir(), "profiles"), f)
	m.now = func() time.Time { return time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC) }
	return m, f
}
func list(t *testing.T, m *Manager) []State {
	t.Helper()
	s, e := m.List()
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestProviderIsolationAndPersistence(t *testing.T) {
	m, f := fixture(t)
	expected := []string{"https://my.residentid.ru", "https://lk.epd47.ru", "https://lk.rtk.spb.ru", "https://lk.rks-energo.ru"}
	initial := list(t, m)
	if len(initial) != 4 {
		t.Fatal(initial)
	}
	for i, s := range initial {
		if s.Status != "not_created" || s.ProfileExists || s.URL != expected[i] {
			t.Fatal(s)
		}
		if err := m.Mark(s.Code, true); err == nil {
			t.Fatal("marked before open")
		}
		if err := m.Open(s.Code); err != nil {
			t.Fatal(err)
		}
		expectedArgs := []string{"edge", "--user-data-dir=" + filepath.Join(m.root, s.Code, "browser"), "--new-window", expected[i]}
		if !reflect.DeepEqual(expectedArgs, f.launches[i]) {
			t.Fatal(f.launches[i])
		}
	}
	for _, s := range list(t, m) {
		if s.Status != "unverified" || !s.ProfileExists || s.LastOpened == "" {
			t.Fatal(s)
		}
	}
	if err := m.Mark(initial[0].Code, true); err != nil {
		t.Fatal(err)
	}
	if err := m.Mark(initial[1].Code, false); err != nil {
		t.Fatal(err)
	}
	reopened := newManager(m.root, f)
	s := list(t, reopened)
	if s[0].Status != "manual" || s[1].Status != "reauth" || s[2].Status != "unverified" || s[0].MarkedAt == "" {
		t.Fatal(s)
	}
	if err := reopened.Open(initial[0].Code); err != nil {
		t.Fatal(err)
	}
	if list(t, reopened)[0].Status != "manual" {
		t.Fatal("reopen altered manual status")
	}
}
func TestInvalidAndFailedOperations(t *testing.T) {
	m, f := fixture(t)
	if m.Open("../outside") == nil || m.Mark("https://example.test", true) == nil || m.Forget("../outside", "УДАЛИТЬ") == nil {
		t.Fatal("unknown code accepted")
	}
	f.browserErr = errors.New("policy blocked")
	if m.Open("rtk") == nil || list(t, m)[2].ProfileExists {
		t.Fatal("blocked browser created profile")
	}
	f.browserErr = nil
	f.launchErr = errors.New("launch failed")
	if m.Open("rtk") == nil {
		t.Fatal("launch failure ignored")
	}
	s := list(t, m)[2]
	if s.LastOpened != "" || s.Status != "unverified" {
		t.Fatal(s)
	}
	if m.Mark("rtk", true) == nil {
		t.Fatal("marked failed launch")
	}
	f.launchErr = nil
	if err := m.Open("rtk"); err != nil {
		t.Fatal(err)
	}
	if m.Forget("rtk", "удалить") == nil {
		t.Fatal("wrong confirmation accepted")
	}
	f.removeErr = errors.New("browser running")
	if m.Forget("rtk", "УДАЛИТЬ") == nil || !list(t, m)[2].ProfileExists {
		t.Fatal("failed deletion")
	}
	f.removeErr = nil
	if err := m.Open("rks"); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(filepath.Dir(m.root), "bills.db")
	if err := os.WriteFile(unrelated, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Forget("rtk", "УДАЛИТЬ"); err != nil {
		t.Fatal(err)
	}
	s2 := list(t, m)
	if s2[2].ProfileExists || s2[2].LastOpened != "" || !s2[3].ProfileExists {
		t.Fatal(s2)
	}
	if got, _ := os.ReadFile(unrelated); string(got) != "synthetic" {
		t.Fatal("unrelated file modified")
	}
}
func TestUnsafeAndCorruptProfile(t *testing.T) {
	m, _ := fixture(t)
	list(t, m)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(m.root, "rtk")); err != nil {
		t.Skip("symlink unavailable")
	}
	if m.Open("rtk") == nil || m.Forget("rtk", "УДАЛИТЬ") == nil || list(t, m)[2].Status != "error" {
		t.Fatal("unsafe profile accepted")
	}
	if err := m.Open("rks"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.root, "rks", "connection.json")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 5000)), 0600); err != nil {
		t.Fatal(err)
	}
	if list(t, m)[3].Status != "error" || m.Open("rks") == nil {
		t.Fatal("corrupt metadata accepted")
	}
}
func TestConcurrentCalls(t *testing.T) {
	m, _ := fixture(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.Open("epd47"); err != nil {
				t.Error(err)
			}
			if _, err := m.List(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
