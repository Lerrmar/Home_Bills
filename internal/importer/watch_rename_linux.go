//go:build linux

package importer

import (
	"golang.org/x/sys/unix"
	"os"
)

func openRename(path string) (*os.File, error) {
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(fd), path), nil
}
func moveOpenFile(_ *os.File, path, dest string) error {
	return unix.Renameat2(unix.AT_FDCWD, path, unix.AT_FDCWD, dest, unix.RENAME_NOREPLACE)
}
