//go:build !windows && !linux

package importer

import "os"

func openRename(path string) (*os.File, error)   { return nil, ErrRead }
func moveOpenFile(_ *os.File, _, _ string) error { return ErrRead }
