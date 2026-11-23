package testutil_test

import (
	"context"
	"testing"

	"nalar/internal/db"
	"nalar/internal/testutil"
)

func TestIntegrationMigrateAndRedis(t *testing.T) {
	pool := testutil.NewPool(t)
	rdb := testutil.NewRedis(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrasi: %v", err)
	}

	var ext string
	if err := pool.QueryRow(ctx, "SELECT extname FROM pg_extension WHERE extname = 'citext'").Scan(&ext); err != nil {
		t.Fatalf("cek extension citext: %v", err)
	}
	if ext != "citext" {
		t.Fatalf("extension citext tidak terpasang, dapat %q", ext)
	}

	if err := rdb.Set(ctx, "kunci", "nilai", 0).Err(); err != nil {
		t.Fatalf("set redis: %v", err)
	}
	got, err := rdb.Get(ctx, "kunci").Result()
	if err != nil {
		t.Fatalf("get redis: %v", err)
	}
	if got != "nilai" {
		t.Fatalf("nilai redis = %q, ingin %q", got, "nilai")
	}
}
