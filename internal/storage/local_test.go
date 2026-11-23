package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestLocalRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal() error = %v", err)
	}

	content := []byte("halo nalar")
	if err := s.Put(ctx, "media/2026/a.txt", bytes.NewReader(content), int64(len(content)), "text/plain"); err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	ok, err := s.Exists(ctx, "media/2026/a.txt")
	if err != nil || !ok {
		t.Fatalf("Exists() = %v, %v; want true, nil", ok, err)
	}

	rc, err := s.Get(ctx, "media/2026/a.txt")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("isi = %q, want %q", got, content)
	}

	info, err := s.Stat(ctx, "media/2026/a.txt")
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Size != int64(len(content)) {
		t.Errorf("Size = %d, want %d", info.Size, len(content))
	}

	if err := s.Delete(ctx, "media/2026/a.txt"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := s.Get(ctx, "media/2026/a.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() setelah Delete error = %v, want ErrNotFound", err)
	}
}

func TestLocalDeleteMissingIsOK(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal() error = %v", err)
	}
	if err := s.Delete(context.Background(), "tidak/ada.txt"); err != nil {
		t.Errorf("Delete() objek tidak ada error = %v, want nil", err)
	}
}

func TestLocalRejectsTraversal(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal() error = %v", err)
	}
	for _, key := range []string{"../luar.txt", "a/../../luar.txt", ""} {
		if _, err := s.Get(context.Background(), key); err == nil {
			t.Errorf("Get(%q) error = nil, want error", key)
		}
	}
}

func TestLocalPresign(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal() error = %v", err)
	}
	u, err := s.PresignGet(context.Background(), "a/b.txt", 0)
	if err != nil {
		t.Fatalf("PresignGet() error = %v", err)
	}
	if !strings.HasPrefix(u, "file://") {
		t.Errorf("PresignGet() = %q, want prefix file://", u)
	}
}
