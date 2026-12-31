package connections

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Native Windows test: exercises real ACL and exclusive handle, without starting a browser.
func TestWindowsProtectedDirectoryAndLock(t *testing.T) {
	w := windowsPlatform{}
	root := filepath.Join(t.TempDir(), "profiles")
	if err := w.protectDir(root); err != nil {
		t.Fatal(err)
	}
	if err := w.protectDir(root); err != nil {
		t.Fatal("reopen protected root:", err)
	}
	child := filepath.Join(root, "test")
	if err := w.protectDir(child); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(child, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("ACL not protected", err)
	}
	release, err := w.lock(root)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := w.lock(root); err == nil {
		second()
		release()
		t.Fatal("lock was not exclusive")
	}
	release()
	release, err = w.lock(root)
	if err != nil {
		t.Fatal(err)
	}
	release()
	ordinary := filepath.Join(root, "ordinary")
	if err := os.Mkdir(ordinary, 0700); err != nil {
		t.Fatal(err)
	}
	if w.protectDir(ordinary) == nil {
		t.Fatal("unprotected inherited ACL accepted")
	}
}

func TestResearchListenerOwnedByProcess(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	if !verifyListener(port, uint32(os.Getpid())) {
		t.Fatal("loopback listener not recognized")
	}
	if verifyListener(port, uint32(os.Getpid())+1) {
		t.Fatal("wrong PID accepted")
	}
}
