//go:build windows

package importer

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func openRename(path string) (*os.File, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	// Hold DELETE access and deny concurrent writers and deletion/rename.
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, e
	}
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return nil, ErrRead
	}
	return os.NewFile(uintptr(h), path), nil
}
func moveOpenFile(f *os.File, path, dest string) error {
	dir := filepath.Dir(path)
	if filepath.Dir(dest) != dir || WatchDirectory(dir) != nil {
		return ErrRead
	}
	p, e := windows.UTF16PtrFromString(dir)
	if e != nil {
		return e
	}
	dh, e := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(dh)
	var di windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(dh, &di); e != nil || di.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || di.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || WatchDirectory(dir) != nil {
		return ErrRead
	}
	// The directory handle denies deletion while the source and target are checked.
	current, e := os.Lstat(path)
	if e != nil {
		return e
	}
	opened, e := f.Stat()
	if e != nil || !sameFile(current, opened) {
		return ErrChanging
	}
	// FILE_RENAME_INFO: zero ReplaceIfExists, NULL RootDirectory, absolute path.
	// Rename the verified handle, not a path that could have been replaced.
	type renameInfo struct {
		Replace uint32
		Root    windows.Handle
		Length  uint32
		Name    [1]uint16
	}
	name, e := windows.UTF16FromString(dest)
	if e != nil {
		return e
	}
	name = name[:len(name)-1]
	var layout renameInfo
	offset := int(unsafe.Offsetof(layout.Name))
	buf := make([]byte, offset+len(name)*2+2)
	info := (*renameInfo)(unsafe.Pointer(&buf[0]))
	info.Length = uint32(len(name) * 2)
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(&buf[offset])), len(name)), name)
	e = windows.SetFileInformationByHandle(windows.Handle(f.Fd()), windows.FileRenameInfo, &buf[0], uint32(len(buf)))
	if e == windows.ERROR_ALREADY_EXISTS || e == windows.ERROR_FILE_EXISTS {
		return os.ErrExist
	}
	return e
}
