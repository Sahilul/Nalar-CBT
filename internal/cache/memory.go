package cache

import (
	"sync"
	"time"
)

// MemoryL1 adalah L1 sederhana berbasis map + mutex dengan TTL.
// Cukup untuk satu node; untuk produksi bisa diganti ristretto.
type MemoryL1 struct {
	mu    sync.RWMutex
	items map[string]entry
	now   func() time.Time
}

type entry struct {
	value   []byte
	expires time.Time
}

// NewMemoryL1 membuat L1 in-memory.
func NewMemoryL1() *MemoryL1 {
	return &MemoryL1{items: make(map[string]entry), now: time.Now}
}

// Get mengambil nilai bila belum kedaluwarsa.
func (m *MemoryL1) Get(key string) ([]byte, bool) {
	m.mu.RLock()
	e, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if !e.expires.IsZero() && m.now().After(e.expires) {
		m.mu.Lock()
		delete(m.items, key)
		m.mu.Unlock()
		return nil, false
	}
	return e.value, true
}

// Set menyimpan nilai dengan TTL (0 = tanpa kedaluwarsa).
func (m *MemoryL1) Set(key string, value []byte, ttl time.Duration) {
	var exp time.Time
	if ttl > 0 {
		exp = m.now().Add(ttl)
	}
	m.mu.Lock()
	m.items[key] = entry{value: value, expires: exp}
	m.mu.Unlock()
}

// Del menghapus kunci.
func (m *MemoryL1) Del(key string) {
	m.mu.Lock()
	delete(m.items, key)
	m.mu.Unlock()
}

// Len mengembalikan jumlah item (untuk test).
func (m *MemoryL1) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.items)
}
