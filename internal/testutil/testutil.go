// Package testutil menyediakan helper untuk test integrasi.
//
// Test integrasi hanya berjalan bila env NALAR_TEST_INTEGRATION=1 dan
// DATABASE_URL/REDIS_ADDR menunjuk ke service compose (DB `nalar_test`,
// Redis DB 15). Tanpa itu, test di-skip agar `go test ./...` tetap cepat.
package testutil

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// IntegrationEnabled melaporkan apakah test integrasi diaktifkan.
func IntegrationEnabled() bool {
	return os.Getenv("NALAR_TEST_INTEGRATION") == "1"
}

// SkipIfNoIntegration melewati test bila integrasi tidak diaktifkan.
func SkipIfNoIntegration(t *testing.T) {
	t.Helper()
	if !IntegrationEnabled() {
		t.Skip("test integrasi dilewati; set NALAR_TEST_INTEGRATION=1")
	}
}

// DatabaseURL mengembalikan URL database test.
func DatabaseURL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://nalar:nalar@postgres:5432/nalar_test?sslmode=disable"
}

// RedisAddr mengembalikan alamat Redis test.
func RedisAddr() string {
	if v := os.Getenv("TEST_REDIS_ADDR"); v != "" {
		return v
	}
	return "redis:6379"
}

// NewPool membuat pool ke database test dan membersihkan schema publik
// sebelum test berjalan.
func NewPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	SkipIfNoIntegration(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, DatabaseURL())
	if err != nil {
		t.Fatalf("buat pool test: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping database test: %v", err)
	}

	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("reset schema test: %v", err)
	}
	return pool
}

// NewRedis membuat client Redis DB 15 dan mengosongkannya.
func NewRedis(t *testing.T) *redis.Client {
	t.Helper()
	SkipIfNoIntegration(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rdb := redis.NewClient(&redis.Options{Addr: RedisAddr(), DB: 15})
	t.Cleanup(func() { _ = rdb.Close() })

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping redis test: %v", err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis test: %v", err)
	}
	return rdb
}

// MustExec menjalankan SQL dan gagal bila error.
func MustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// UniqueName membuat nama unik per test untuk menghindari bentrok.
func UniqueName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("%s_%d", t.Name(), time.Now().UnixNano())
}
