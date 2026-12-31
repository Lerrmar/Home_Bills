//go:build !windows

package importer

import "os"

func plainPath(path string) bool {
	i, e := os.Lstat(path)
	return e == nil && i.Mode()&os.ModeSymlink == 0
}
func openStable(path string) (*os.File, error) { return os.Open(path) }

func localDrive(string) bool { return true }
