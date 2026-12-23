package service

import (
	"sync"
	"time"
)

// recentTTL adalah umur data yang boleh dipakai ulang oleh cek status siswa.
// Perubahan pengawas terlihat paling lambat setelah durasi ini.
const recentTTL = 5 * time.Second

type recentItem[V any] struct {
	at  time.Time
	val V
}

// recentCache menyimpan hasil baca database yang sama untuk semua siswa,
// supaya ribuan cek status tidak masing-masing membacanya ulang.
type recentCache[K comparable, V any] struct {
	mu sync.Mutex
	m  map[K]recentItem[V]
}

// load mengembalikan nilai yang masih baru, atau memanggil read. Galat tidak
// disimpan.
func (c *recentCache[K, V]) load(key K, read func() (V, error)) (V, error) {
	c.mu.Lock()
	it, ok := c.m[key]
	c.mu.Unlock()
	if ok && time.Since(it.at) < recentTTL {
		return it.val, nil
	}
	at := time.Now()
	val, err := read()
	if err != nil {
		return val, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = make(map[K]recentItem[V])
	}
	for k, old := range c.m {
		if at.Sub(old.at) >= recentTTL {
			delete(c.m, k)
		}
	}
	c.m[key] = recentItem[V]{at: at, val: val}
	return val, nil
}

func (c *recentCache[K, V]) drop(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, key)
}
