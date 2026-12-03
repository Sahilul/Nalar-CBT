package monitor

import (
	"fmt"
	"sync"
	"testing"
)

// TestBroadcastUnregisterRace: Broadcast yang masih memegang klien saat
// Unregister berjalan tidak boleh panic "send on closed channel".
// Jalankan dengan -race.
func TestBroadcastUnregisterRace(t *testing.T) {
	h := NewHub()
	for round := 0; round < 200; round++ {
		ids := make([]string, 20)
		for i := range ids {
			ids[i] = fmt.Sprintf("c-%d-%d", round, i)
			h.Register(ids[i], "")
		}
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 50; j++ {
					h.BroadcastJSON("update", "", j)
				}
			}()
		}
		for _, id := range ids {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				h.Unregister(id)
			}(id)
		}
		wg.Wait()
	}
	if n := h.Count(); n != 0 {
		t.Fatalf("semua klien harus terhapus, sisa %d", n)
	}
}

func TestClientSendAfterClose(t *testing.T) {
	c := newClient("a", "")
	c.Send(Message{Type: "x"})
	c.Close()
	c.Close() // dua kali tidak panic
	c.Send(Message{Type: "y"})
	select {
	case <-c.Done():
	default:
		t.Fatal("Done harus tertutup setelah Close")
	}
	if got := len(c.Messages()); got != 1 {
		t.Fatalf("pesan setelah Close harus dibuang, isi kanal %d", got)
	}
}
