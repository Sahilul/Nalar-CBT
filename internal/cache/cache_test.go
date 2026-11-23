package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// fakeRedis adalah tiruan minimal redis.UniversalClient untuk test.
// Hanya method yang dipakai Cache yang diimplementasikan; sisanya panic.
type fakeRedis struct {
	redis.UniversalClient
	data map[string][]byte
	down bool
}

func newFakeRedis() *fakeRedis { return &fakeRedis{data: map[string][]byte{}} }

func (f *fakeRedis) Get(_ context.Context, key string) *redis.StringCmd {
	cmd := redis.NewStringCmd(context.Background())
	if f.down {
		cmd.SetErr(errors.New("redis down"))
		return cmd
	}
	v, ok := f.data[key]
	if !ok {
		cmd.SetErr(redis.Nil)
		return cmd
	}
	cmd.SetVal(string(v))
	return cmd
}

func (f *fakeRedis) Set(_ context.Context, key string, value any, _ time.Duration) *redis.StatusCmd {
	cmd := redis.NewStatusCmd(context.Background())
	if f.down {
		cmd.SetErr(errors.New("redis down"))
		return cmd
	}
	switch v := value.(type) {
	case []byte:
		f.data[key] = v
	case string:
		f.data[key] = []byte(v)
	}
	cmd.SetVal("OK")
	return cmd
}

func (f *fakeRedis) Del(_ context.Context, keys ...string) *redis.IntCmd {
	cmd := redis.NewIntCmd(context.Background())
	if f.down {
		cmd.SetErr(errors.New("redis down"))
		return cmd
	}
	var n int64
	for _, k := range keys {
		if _, ok := f.data[k]; ok {
			delete(f.data, k)
			n++
		}
	}
	cmd.SetVal(n)
	return cmd
}

func TestCacheMissThenHit(t *testing.T) {
	ctx := context.Background()
	rdb := newFakeRedis()
	c := New(NewMemoryL1(), rdb)

	if _, err := c.Get(ctx, "k"); !errors.Is(err, ErrMiss) {
		t.Fatalf("Get() error = %v, want ErrMiss", err)
	}
	if err := c.Set(ctx, "k", []byte("v"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	got, err := c.Get(ctx, "k")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if string(got) != "v" {
		t.Errorf("Get() = %q, want v", got)
	}
}

func TestCacheL1ServesWithoutRedis(t *testing.T) {
	ctx := context.Background()
	rdb := newFakeRedis()
	c := New(NewMemoryL1(), rdb)

	if err := c.Set(ctx, "k", []byte("v"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	rdb.down = true // Redis mati, L1 harus tetap melayani
	got, err := c.Get(ctx, "k")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if string(got) != "v" {
		t.Errorf("Get() = %q, want v", got)
	}
}

func TestCacheDelete(t *testing.T) {
	ctx := context.Background()
	rdb := newFakeRedis()
	l1 := NewMemoryL1()
	c := New(l1, rdb)

	if err := c.Set(ctx, "a", []byte("1"), time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	if err := c.Delete(ctx, "a"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := c.Get(ctx, "a"); !errors.Is(err, ErrMiss) {
		t.Errorf("Get() setelah Delete error = %v, want ErrMiss", err)
	}
	if l1.Len() != 0 {
		t.Errorf("L1 masih berisi %d item", l1.Len())
	}
}

func TestGetOrLoad(t *testing.T) {
	ctx := context.Background()
	c := New(NewMemoryL1(), newFakeRedis())

	type payload struct{ N int }
	calls := 0
	load := func(context.Context) (payload, error) {
		calls++
		return payload{N: 42}, nil
	}

	first, err := GetOrLoad(ctx, c, "p", time.Minute, load)
	if err != nil {
		t.Fatalf("GetOrLoad() error = %v", err)
	}
	second, err := GetOrLoad(ctx, c, "p", time.Minute, load)
	if err != nil {
		t.Fatalf("GetOrLoad() error = %v", err)
	}
	if first.N != 42 || second.N != 42 {
		t.Errorf("nilai = %d/%d, want 42/42", first.N, second.N)
	}
	if calls != 1 {
		t.Errorf("load dipanggil %d kali, want 1", calls)
	}
}

func TestGetOrLoadPropagatesError(t *testing.T) {
	ctx := context.Background()
	c := New(NewMemoryL1(), newFakeRedis())
	wantErr := errors.New("db error")

	_, err := GetOrLoad(ctx, c, "p", time.Minute, func(context.Context) (int, error) {
		return 0, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Errorf("GetOrLoad() error = %v, want %v", err, wantErr)
	}
}

func TestMemoryL1Expiry(t *testing.T) {
	now := time.Now()
	m := NewMemoryL1()
	m.now = func() time.Time { return now }

	m.Set("k", []byte("v"), time.Second)
	if _, ok := m.Get("k"); !ok {
		t.Fatal("Get() = miss, want hit")
	}
	now = now.Add(2 * time.Second)
	if _, ok := m.Get("k"); ok {
		t.Error("Get() = hit setelah kedaluwarsa, want miss")
	}
}
