// Package storage adalah abstraksi penyimpanan file (lokal atau S3/MinIO).
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound dikembalikan bila objek tidak ada.
var ErrNotFound = errors.New("storage: objek tidak ditemukan")

// ObjectInfo adalah metadata objek.
type ObjectInfo struct {
	Key         string
	Size        int64
	ContentType string
	ModifiedAt  time.Time
}

// Storage adalah antarmuka penyimpanan objek.
type Storage interface {
	// Put menyimpan objek. contentType boleh kosong (akan ditebak dari ekstensi).
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Get membuka objek untuk dibaca. Pemanggil wajib menutup reader.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete menghapus objek. Tidak error bila objek tidak ada.
	Delete(ctx context.Context, key string) error
	// Exists melaporkan apakah objek ada.
	Exists(ctx context.Context, key string) (bool, error)
	// Stat mengambil metadata objek.
	Stat(ctx context.Context, key string) (ObjectInfo, error)
	// PresignGet membuat URL sementara untuk mengunduh objek.
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// Open membuka penyimpanan sesuai driver: "local" (folder dir di disk
// server) atau S3/MinIO (bawaan).
func Open(ctx context.Context, driver, dir string, s3 S3Config) (Storage, error) {
	if driver == "local" {
		l, err := NewLocal(dir)
		if err != nil {
			return nil, err
		}
		return l, nil
	}
	s, err := NewS3(ctx, s3)
	if err != nil {
		return nil, err
	}
	return s, nil
}
