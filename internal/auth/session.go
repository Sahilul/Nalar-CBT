package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrSessionNotFound menandakan sesi tidak ada atau kedaluwarsa.
var ErrSessionNotFound = errors.New("sesi tidak ditemukan")

// Session adalah data sesi login yang disimpan di Redis.
type Session struct {
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	RoleCode  string    `json:"role_code"`
	RoleName  string    `json:"role_name"`
	CSRFToken string    `json:"csrf_token"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// SessionStore menyimpan sesi di Redis.
type SessionStore struct {
	rdb    redis.UniversalClient
	prefix string
	ttl    time.Duration
}

// NewSessionStore membuat SessionStore.
func NewSessionStore(rdb redis.UniversalClient, ttl time.Duration) *SessionStore {
	return &SessionStore{rdb: rdb, prefix: "nalar:sess:", ttl: ttl}
}

// TTL mengembalikan masa berlaku sesi.
func (s *SessionStore) TTL() time.Duration { return s.ttl }

func (s *SessionStore) key(id string) string { return s.prefix + id }

// userKey adalah set ID sesi milik satu pengguna, dipakai untuk mencabut
// semua sesinya sekaligus (nonaktif, hapus, ganti role, ganti password).
func (s *SessionStore) userKey(userID string) string { return "nalar:usess:" + userID }

// NewID membuat ID sesi acak 32 byte.
func NewID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("baca id acak: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create menyimpan sesi baru dan mengembalikan ID-nya.
func (s *SessionStore) Create(ctx context.Context, sess Session) (string, error) {
	id, err := NewID()
	if err != nil {
		return "", err
	}
	csrf, err := NewID()
	if err != nil {
		return "", err
	}

	now := time.Now()
	sess.CSRFToken = csrf
	sess.CreatedAt = now
	sess.ExpiresAt = now.Add(s.ttl)

	data, err := json.Marshal(sess)
	if err != nil {
		return "", fmt.Errorf("encode sesi: %w", err)
	}
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, s.key(id), data, s.ttl)
	if sess.UserID != "" {
		pipe.SAdd(ctx, s.userKey(sess.UserID), id)
		pipe.Expire(ctx, s.userKey(sess.UserID), s.ttl)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return "", fmt.Errorf("simpan sesi: %w", err)
	}
	return id, nil
}

// Get mengambil sesi berdasarkan ID.
func (s *SessionStore) Get(ctx context.Context, id string) (Session, error) {
	var sess Session
	if id == "" {
		return sess, ErrSessionNotFound
	}
	data, err := s.rdb.Get(ctx, s.key(id)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return sess, ErrSessionNotFound
		}
		return sess, fmt.Errorf("baca sesi: %w", err)
	}
	if err := json.Unmarshal(data, &sess); err != nil {
		return sess, fmt.Errorf("decode sesi: %w", err)
	}
	return sess, nil
}

// Touch memperpanjang masa berlaku sesi (sliding expiration) beserta set
// sesi penggunanya.
func (s *SessionStore) Touch(ctx context.Context, id, userID string) error {
	pipe := s.rdb.Pipeline()
	pipe.Expire(ctx, s.key(id), s.ttl)
	if userID != "" {
		pipe.Expire(ctx, s.userKey(userID), s.ttl)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// Delete menghapus sesi (logout).
func (s *SessionStore) Delete(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	if sess, err := s.Get(ctx, id); err == nil && sess.UserID != "" {
		_ = s.rdb.SRem(ctx, s.userKey(sess.UserID), id).Err()
	}
	return s.rdb.Del(ctx, s.key(id)).Err()
}

// DeleteUser menghapus semua sesi milik satu pengguna, kecuali sesi keep
// (boleh kosong). Mengembalikan jumlah sesi yang dihapus.
func (s *SessionStore) DeleteUser(ctx context.Context, userID, keep string) (int, error) {
	if userID == "" {
		return 0, nil
	}
	ids, err := s.rdb.SMembers(ctx, s.userKey(userID)).Result()
	if err != nil {
		return 0, fmt.Errorf("baca sesi pengguna: %w", err)
	}
	pipe := s.rdb.TxPipeline()
	n := 0
	for _, id := range ids {
		if id == keep {
			continue
		}
		pipe.Del(ctx, s.key(id))
		pipe.SRem(ctx, s.userKey(userID), id)
		n++
	}
	if n == 0 {
		return 0, nil
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("hapus sesi pengguna: %w", err)
	}
	return n, nil
}
