package legacyprofiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanupScope(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "HomeBills.BrowserProfiles")
	for _, p := range []string{filepath.Join(root, "residentid", "browser"), filepath.Join(root, "unknown"), filepath.Join(base, "Microsoft", "Edge")} {
		if e := os.MkdirAll(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	check := func(p string) error {
		info, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return os.ErrPermission
		}
		return nil
	}
	lock := func(string) (func(), error) { return func() {}, nil }
	closed := func() (bool, error) { return false, nil }
	if _, e := cleanup(root, "", check, lock, closed); e == nil {
		t.Fatal("no confirmation")
	}
	if _, e := cleanup(root, Confirmation, check, lock, func() (bool, error) { return true, nil }); e == nil {
		t.Fatal("active Edge")
	}
	if e := os.Symlink(filepath.Join(base, "Microsoft"), filepath.Join(root, "rks")); e == nil {
		if _, e := cleanup(root, Confirmation, check, lock, closed); e == nil {
			t.Fatal("link accepted")
		}
		if _, e := os.Stat(filepath.Join(root, "residentid")); e != nil {
			t.Fatal("partial removal")
		}
		os.Remove(filepath.Join(root, "rks"))
	}
	if count, e := cleanup(root, Confirmation, check, lock, closed); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	for _, p := range []string{filepath.Join(root, "unknown"), filepath.Join(base, "Microsoft", "Edge")} {
		if _, e := os.Stat(p); e != nil {
			t.Fatal(e)
		}
	}
	if count, e := cleanup(root, Confirmation, check, lock, closed); e != nil || count != 0 {
		t.Fatal(count, e)
	}
}
