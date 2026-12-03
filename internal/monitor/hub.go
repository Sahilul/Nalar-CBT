// Package monitor menyediakan hub WebSocket untuk pemantauan ujian realtime.
package monitor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

// ChannelMonitor adalah kanal Redis Pub/Sub untuk fan-out antar node (F6S.3).
const ChannelMonitor = "nalar:monitor"

// Message adalah pesan yang dikirim ke klien monitor.
type Message struct {
	// Type adalah jenis pesan, mis. "snapshot", "update", "broadcast".
	Type string `json:"type"`
	// ScheduleID adalah jadwal yang dipantau (kosong untuk semua).
	ScheduleID string `json:"schedule_id,omitempty"`
	// Data berisi muatan pesan.
	Data any `json:"data,omitempty"`
	// At adalah waktu pesan dibuat.
	At time.Time `json:"at"`
	// Origin adalah node pengirim; node tidak memproses ulang pesannya sendiri
	// yang kembali lewat Redis.
	Origin string `json:"origin,omitempty"`
}

// Client adalah satu koneksi monitor.
type Client struct {
	// ID adalah identitas unik koneksi.
	ID string
	// ScheduleID adalah jadwal yang dipantau; kosong berarti semua jadwal.
	ScheduleID string
	// send adalah kanal keluar berbuffer. Kanal ini tidak pernah ditutup:
	// Broadcast bisa masih memegang klien saat Unregister berjalan, dan
	// mengirim ke kanal tertutup membuat panic.
	send chan Message
	// done ditutup saat klien ditutup.
	done chan struct{}
	// mu menjaga closed dan pengiriman ke send.
	mu     sync.Mutex
	closed bool
}

func newClient(id, scheduleID string) *Client {
	return &Client{
		ID:         id,
		ScheduleID: scheduleID,
		send:       make(chan Message, 64),
		done:       make(chan struct{}),
	}
}

// Send mengirim pesan ke klien tanpa memblokir; pesan dibuang bila buffer
// penuh atau klien sudah ditutup.
func (c *Client) Send(m Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- m:
	default:
	}
}

// Messages mengembalikan kanal pesan keluar. Kanal tidak pernah ditutup;
// pakai Done untuk tahu klien sudah ditutup.
func (c *Client) Messages() <-chan Message { return c.send }

// Done mengembalikan kanal yang ditutup saat klien ditutup.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close menandai klien tertutup; Send berikutnya diabaikan.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	close(c.done)
}

// Hub mengelola kumpulan klien monitor dan menyebarkan pesan.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client
	seq     uint64
	// pub adalah publisher Redis untuk fan-out antar node; boleh nil.
	pub Publisher
	// node adalah identitas acak node ini (lihat Message.Origin).
	node string
}

// Publisher adalah antarmuka minimal Redis Pub/Sub yang dipakai hub.
type Publisher interface {
	Publish(ctx context.Context, channel string, message any) error
}

// NewHub membuat hub kosong.
func NewHub() *Hub {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &Hub{clients: make(map[string]*Client), node: hex.EncodeToString(b)}
}

// SetPublisher memasang publisher Redis agar pesan diteruskan ke node lain.
func (h *Hub) SetPublisher(p Publisher) {
	h.mu.Lock()
	h.pub = p
	h.mu.Unlock()
}

// Register mendaftarkan klien baru dan mengembalikannya.
func (h *Hub) Register(id, scheduleID string) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	c := newClient(id, scheduleID)
	h.clients[id] = c
	return c
}

// Unregister menghapus klien dan menutupnya.
func (h *Hub) Unregister(id string) {
	h.mu.Lock()
	c, ok := h.clients[id]
	if ok {
		delete(h.clients, id)
	}
	h.mu.Unlock()
	if ok {
		c.Close()
	}
}

// Count mengembalikan jumlah klien terdaftar.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Broadcast mengirim pesan ke semua klien yang memantau jadwal terkait.
// Klien dengan ScheduleID kosong menerima semua pesan.
func (h *Hub) Broadcast(m Message) {
	if m.At.IsZero() {
		m.At = time.Now()
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.clients))
	for _, c := range h.clients {
		if c.ScheduleID == "" || m.ScheduleID == "" || c.ScheduleID == m.ScheduleID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.Send(m)
	}
}

// BroadcastJSON menyebarkan pesan dengan Data yang di-encode sebagai JSON mentah.
func (h *Hub) BroadcastJSON(typ, scheduleID string, data any) {
	h.Broadcast(Message{Type: typ, ScheduleID: scheduleID, Data: data})
}

// Publish menyebarkan pesan ke klien lokal dan meneruskannya ke node lain
// lewat Redis Pub/Sub. Node penerima memanggil DeliverLocal agar tidak
// memantulkan pesan kembali.
func (h *Hub) Publish(ctx context.Context, m Message) {
	if m.Origin == "" {
		m.Origin = h.node
	}
	h.Broadcast(m)
	h.mu.RLock()
	pub := h.pub
	h.mu.RUnlock()
	if pub == nil {
		return
	}
	raw, err := m.Encode()
	if err != nil {
		return
	}
	_ = pub.Publish(ctx, ChannelMonitor, raw)
}

// DeliverLocal menyebarkan pesan yang diterima dari Redis ke klien lokal saja.
func (h *Hub) DeliverLocal(raw []byte) {
	var m Message
	if err := json.Unmarshal(raw, &m); err != nil {
		return
	}
	if m.Origin != "" && m.Origin == h.node {
		return // pesan node ini sendiri, sudah dikirim saat Publish
	}
	h.Broadcast(m)
}

// Encode mengubah pesan menjadi JSON.
func (m Message) Encode() ([]byte, error) { return json.Marshal(m) }

// PublishRemote mengirim pesan ke semua node aplikasi lewat Redis saja. Dipakai
// proses tanpa hub (worker), mis. saat auto-submit mengubah status peserta.
func PublishRemote(ctx context.Context, pub Publisher, m Message) error {
	if m.At.IsZero() {
		m.At = time.Now()
	}
	raw, err := m.Encode()
	if err != nil {
		return err
	}
	return pub.Publish(ctx, ChannelMonitor, raw)
}
