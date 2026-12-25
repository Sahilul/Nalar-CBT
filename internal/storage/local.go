package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Local adalah Storage berbasis filesystem, dipakai untuk development dan
// profil single-server tanpa MinIO.
type Local struct {
	root string
}

// NewLocal membuat storage lokal di direktori root (dibuat bila belum ada).
func NewLocal(root string) (*Local, error) {
	if root == "" {
		return nil, errors.New("storage: root kosong")
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("storage: buat root: %w", err)
	}
	return &Local{root: root}, nil
}

// path mengubah key menjadi path aman di dalam root (mencegah path traversal).
func (l *Local) path(key string) (string, error) {
	clean := filepath.Clean("/" + key)
	// IsLocal juga menolak nama yang punya arti khusus di Windows, misalnya NUL.
	if strings.Contains(clean, "..") || !filepath.IsLocal(strings.TrimPrefix(clean, string(filepath.Separator))) {
		return "", fmt.Errorf("storage: key tidak valid %q", key)
	}
	return filepath.Join(l.root, clean), nil
}

// Put menyimpan objek.
func (l *Local) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("storage: buat direktori: %w", err)
	}
	f, err := os.Create(p)
	if err != nil {
		return fmt.Errorf("storage: buat file: %w", err)
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return fmt.Errorf("storage: tulis file: %w", err)
	}
	return nil
}

// Get membuka objek.
func (l *Local) Get(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.path(key)
	if err != nil {
		return nil, err
	}
	f, err := buka(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return f, nil
}

// Delete menghapus objek.
func (l *Local) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Exists melaporkan keberadaan objek.
func (l *Local) Exists(_ context.Context, key string) (bool, error) {
	p, err := l.path(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// Stat mengambil metadata objek.
func (l *Local) Stat(_ context.Context, key string) (ObjectInfo, error) {
	p, err := l.path(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ObjectInfo{}, ErrNotFound
		}
		return ObjectInfo{}, err
	}
	return ObjectInfo{Key: key, Size: fi.Size(), ModifiedAt: fi.ModTime()}, nil
}

// PresignGet tidak didukung storage lokal; kembalikan path file.
func (l *Local) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	p, err := l.path(key)
	if err != nil {
		return "", err
	}
	return "file://" + p, nil
}
