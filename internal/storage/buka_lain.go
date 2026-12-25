//go:build !windows

package storage

import "os"

func buka(path string) (*os.File, error) { return os.Open(path) } //nolint:gosec // path sudah diperiksa Local.path
