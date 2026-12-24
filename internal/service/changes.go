package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	changeDelay = 300 * time.Millisecond
	changeChunk = 500
)

// changeBatch mengumpulkan attempt yang berubah lalu memberitahukannya
// sekaligus. Saat ratusan siswa mulai atau mengumpulkan bersamaan, Monitor
// cukup membaca database beberapa kali per detik, bukan sekali per siswa.
type changeBatch struct {
	fn func(ctx context.Context, ids []uuid.UUID)

	mu      sync.Mutex
	ids     map[uuid.UUID]struct{}
	running bool
}

func (b *changeBatch) add(id uuid.UUID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ids == nil {
		b.ids = map[uuid.UUID]struct{}{}
	}
	b.ids[id] = struct{}{}
	if !b.running {
		b.running = true
		go b.run()
	}
}

func (b *changeBatch) run() {
	for {
		time.Sleep(changeDelay)
		b.mu.Lock()
		if len(b.ids) == 0 {
			b.running = false
			b.mu.Unlock()
			return
		}
		ids := make([]uuid.UUID, 0, min(len(b.ids), changeChunk))
		for id := range b.ids {
			if len(ids) == changeChunk {
				break
			}
			ids = append(ids, id)
			delete(b.ids, id)
		}
		b.mu.Unlock()
		b.send(ids)
	}
}

func (b *changeBatch) send(ids []uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b.fn(ctx, ids)
}
