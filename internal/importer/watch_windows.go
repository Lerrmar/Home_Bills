//go:build windows

package importer

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func plainPath(path string) bool {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return false
	}
	attrs, e := windows.GetFileAttributes(p)
	return e == nil && attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
func openStable(path string) (*os.File, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), path), nil
}

func localDrive(path string) bool {
	root := filepath.VolumeName(path) + `\`
	p, e := windows.UTF16PtrFromString(root)
	if e != nil {
		return false
	}
	typ := windows.GetDriveType(p)
	return typ == windows.DRIVE_FIXED || typ == windows.DRIVE_REMOVABLE || typ == windows.DRIVE_RAMDISK
}
