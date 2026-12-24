package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestChangeBatchCollects(t *testing.T) {
	var mu sync.Mutex
	seen, calls := map[uuid.UUID]int{}, 0
	b := &changeBatch{fn: func(_ context.Context, ids []uuid.UUID) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if len(ids) > changeChunk {
			t.Errorf("sekali kirim %d, paling banyak %d", len(ids), changeChunk)
		}
		for _, id := range ids {
			seen[id]++
		}
	}}
	ids := make([]uuid.UUID, changeChunk+200)
	for i := range ids {
		ids[i] = uuid.New()
		b.add(ids[i])
		b.add(ids[i])
	}
	idle := func() {
		t.Helper()
		for range 100 {
			time.Sleep(50 * time.Millisecond)
			b.mu.Lock()
			done := !b.running
			b.mu.Unlock()
			if done {
				return
			}
		}
		t.Fatal("pengumpul tidak berhenti")
	}
	idle()
	mu.Lock()
	if len(seen) != len(ids) || calls != 2 {
		t.Fatalf("terkirim %d attempt dalam %d kali, mau %d dalam 2", len(seen), calls, len(ids))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("%s terkirim %d kali", id, n)
		}
	}
	mu.Unlock()
	// Perubahan sesudahnya tetap terkirim.
	b.add(ids[0])
	idle()
	mu.Lock()
	defer mu.Unlock()
	if seen[ids[0]] != 2 {
		t.Fatalf("perubahan berikutnya terkirim %d kali, mau 2", seen[ids[0]])
	}
}
