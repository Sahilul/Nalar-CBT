// Package cache menyediakan cache dua lapis: L1 in-memory (map + mutex, lihat
// memory.go) dan L2 Redis, dengan pola cache-aside.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrMiss dikembalikan bila kunci tidak ada di cache mana pun.
var ErrMiss = errors.New("cache: miss")

// L1 adalah cache in-memory lokal per node.
type L1 interface {
	Get(key string) ([]byte, bool)
	Set(key string, value []byte, ttl time.Duration)
	Del(key string)
}

// Cache menggabungkan L1 dan Redis.
type Cache struct {
	l1  L1
	rdb redis.UniversalClient
	// l1TTL adalah masa simpan di L1 (lebih pendek dari L2 agar konsisten).
	l1TTL time.Duration
}

// New membuat Cache. l1 boleh nil (hanya Redis). rdb wajib.
func New(l1 L1, rdb redis.UniversalClient) *Cache {
	return &Cache{l1: l1, rdb: rdb, l1TTL: 30 * time.Second}
}

// Get mengambil nilai mentah. Urutan: L1 → Redis (lalu isi L1).
func (c *Cache) Get(ctx context.Context, key string) ([]byte, error) {
	if c.l1 != nil {
		if v, ok := c.l1.Get(key); ok {
			return v, nil
		}
	}
	v, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrMiss
		}
		return nil, err
	}
	if c.l1 != nil {
		c.l1.Set(key, v, c.l1TTL)
	}
	return v, nil
}

// Set menyimpan nilai mentah ke Redis dan L1.
func (c *Cache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := c.rdb.Set(ctx, key, value, ttl).Err(); err != nil {
		return err
	}
	if c.l1 != nil {
		l1ttl := ttl
		if l1ttl <= 0 || l1ttl > c.l1TTL {
			l1ttl = c.l1TTL
		}
		c.l1.Set(key, value, l1ttl)
	}
	return nil
}

// Delete menghapus kunci dari L1 dan Redis.
func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		if c.l1 != nil {
			c.l1.Del(k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

// GetJSON mengambil nilai dan meng-unmarshal ke dst. Mengembalikan ErrMiss bila tidak ada.
func (c *Cache) GetJSON(ctx context.Context, key string, dst any) error {
	b, err := c.Get(ctx, key)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

// SetJSON memarshal v lalu menyimpannya.
func (c *Cache) SetJSON(ctx context.Context, key string, v any, ttl time.Duration) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.Set(ctx, key, b, ttl)
}

// GetOrLoad menerapkan pola cache-aside: coba cache, jika miss panggil load,
// simpan hasilnya, lalu kembalikan. Nilai nil dari load tidak di-cache.
func GetOrLoad[T any](ctx context.Context, c *Cache, key string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	var zero T
	var out T
	err := c.GetJSON(ctx, key, &out)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, ErrMiss) {
		return zero, err
	}
	v, err := load(ctx)
	if err != nil {
		return zero, err
	}
	if err := c.SetJSON(ctx, key, v, ttl); err != nil {
		// Gagal menulis cache bukan alasan menggagalkan request.
		return v, nil
	}
	return v, nil
}
