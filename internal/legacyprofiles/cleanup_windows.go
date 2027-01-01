package legacyprofiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Clean(confirmation string) (int, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || dir == "" {
		return 0, errors.New("Локальная папка профилей недоступна")
	}
	return cleanup(filepath.Join(dir, "HomeBills.BrowserProfiles"), confirmation, checkPath, lock, edgeRunning)
}
func checkPath(path string) error {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	attr, e := windows.GetFileAttributes(p)
	if e != nil {
		return &os.PathError{Op: "attributes", Path: path, Err: e}
	}
	if attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("reparse point")
	}
	return nil
}
func lock(root string) (func(), error) {
	path := filepath.Join(root, "manager.lock")
	if e := checkPath(path); e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, e
	}
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return nil, errors.New("invalid lock")
	}
	return func() { windows.CloseHandle(h) }, nil
}
func edgeRunning() (bool, error) {
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return false, e
	}
	defer windows.CloseHandle(snap)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for e = windows.Process32First(snap, &entry); e == nil; e = windows.Process32Next(snap, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "msedge.exe") {
			return true, nil
		}
	}
	if !errors.Is(e, windows.ERROR_NO_MORE_FILES) {
		return false, e
	}
	return false, nil
}
