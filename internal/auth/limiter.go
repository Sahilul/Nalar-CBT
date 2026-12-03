package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// LoginLimiter membatasi percobaan login gagal per kunci memakai Redis.
type LoginLimiter struct {
	rdb    redis.UniversalClient
	max    int64
	window time.Duration
	prefix string
}

// NewLoginLimiter membuat limiter dengan `max` percobaan per `window`.
func NewLoginLimiter(rdb redis.UniversalClient, max int64, window time.Duration) *LoginLimiter {
	return &LoginLimiter{rdb: rdb, max: max, window: window, prefix: "nalar:login:"}
}

// WithPrefix mengganti awalan key Redis, supaya dua limiter (mis. per akun
// dan per IP) tidak memakai key yang sama.
func (l *LoginLimiter) WithPrefix(prefix string) *LoginLimiter {
	l.prefix = prefix
	return l
}

// Allowed melaporkan apakah percobaan berikutnya masih diizinkan.
func (l *LoginLimiter) Allowed(ctx context.Context, key string) (bool, error) {
	n, err := l.rdb.Get(ctx, l.prefix+key).Int64()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return true, nil
		}
		return false, fmt.Errorf("baca hitungan login: %w", err)
	}
	return n < l.max, nil
}

// Fail menambah hitungan gagal dan mengembalikan jumlah percobaan tersisa.
func (l *LoginLimiter) Fail(ctx context.Context, key string) (int64, error) {
	k := l.prefix + key
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.Expire(ctx, k, l.window)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("catat login gagal: %w", err)
	}
	remaining := l.max - incr.Val()
	if remaining < 0 {
		remaining = 0
	}
	return remaining, nil
}

// Reset menghapus hitungan (login berhasil).
func (l *LoginLimiter) Reset(ctx context.Context, key string) error {
	return l.rdb.Del(ctx, l.prefix+key).Err()
}

// Max mengembalikan batas percobaan.
func (l *LoginLimiter) Max() int64 { return l.max }
