package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// memTokenStore adalah penyimpanan token di memori untuk uji unit.
type memTokenStore struct {
	mu   sync.Mutex
	rows []*ExamToken
}

func (m *memTokenStore) lock(context.Context) error { return nil }

func (m *memTokenStore) latest(match func(*ExamToken) bool) *ExamToken {
	var out *ExamToken
	for _, t := range m.rows {
		if match(t) && (out == nil || t.StartsAt.After(out.StartsAt)) {
			out = t
		}
	}
	if out == nil {
		return nil
	}
	c := *out
	return &c
}

func (m *memTokenStore) active(context.Context) (*ExamToken, error) {
	return m.latest(func(t *ExamToken) bool { return t.RevokedAt == nil && t.ReplacedAt == nil }), nil
}
func (m *memTokenStore) previous(context.Context) (*ExamToken, error) {
	return m.latest(func(t *ExamToken) bool { return t.RevokedAt == nil && t.ReplacedAt != nil }), nil
}
func (m *memTokenStore) find(_ context.Context, v string) (*ExamToken, error) {
	return m.latest(func(t *ExamToken) bool { return strings.EqualFold(t.Value, v) }), nil
}
func (m *memTokenStore) insert(_ context.Context, t ExamToken, _ uuid.UUID) (*ExamToken, error) {
	t.ID = uuid.New()
	m.rows = append(m.rows, &t)
	c := t
	return &c, nil
}
func (m *memTokenStore) markReplaced(_ context.Context, id uuid.UUID, at time.Time) error {
	for _, t := range m.rows {
		if t.ID == id {
			a := at
			t.ReplacedAt = &a
		}
	}
	return nil
}
func (m *memTokenStore) revokeAll(context.Context) (int64, error) {
	var n int64
	for _, t := range m.rows {
		if t.RevokedAt == nil {
			now := time.Now()
			t.RevokedAt = &now
			n++
		}
	}
	return n, nil
}
func (m *memTokenStore) incUse(_ context.Context, id uuid.UUID) error {
	for _, t := range m.rows {
		if t.ID == id {
			t.UsedCount++
		}
	}
	return nil
}

type tokenClock struct{ t time.Time }

func (c *tokenClock) now() time.Time      { return c.t }
func (c *tokenClock) add(d time.Duration) { c.t = c.t.Add(d) }

func newTestTokenService(interval *int) (*TokenService, *memTokenStore, *tokenClock) {
	store := &memTokenStore{}
	clock := &tokenClock{t: time.Date(2026, 12, 3, 7, 0, 0, 0, time.UTC)}
	s := &TokenService{
		interval: func(context.Context) int { return *interval },
		now:      clock.now,
	}
	s.tx = func(_ context.Context, _ bool, fn func(tokenStore) error) error {
		store.mu.Lock()
		defer store.mu.Unlock()
		return fn(store)
	}
	return s, store, clock
}

func TestTokenNoneUntilCreated(t *testing.T) {
	iv := 15
	s, _, _ := newTestTokenService(&iv)
	ctx := context.Background()
	st, err := s.State(ctx)
	if err != nil || st.Active != nil {
		t.Fatalf("belum ada token: %+v %v", st, err)
	}
	if _, err := s.Accept(ctx, "ABCDEF"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("tanpa token harus invalid, dapat %v", err)
	}
}

func TestTokenAutoRotationAndGrace(t *testing.T) {
	iv := 15
	s, store, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, err := s.Create(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Accept(ctx, strings.ToLower(first.Value)); err != nil {
		t.Fatalf("token aktif (huruf kecil) harus diterima: %v", err)
	}
	clock.add(14*time.Minute + 59*time.Second)
	st, _ := s.State(ctx)
	if st.Active.ID != first.ID {
		t.Fatal("belum waktunya berganti")
	}
	clock.add(2 * time.Second) // 15:01 sejak dibuat
	st, _ = s.State(ctx)
	if st.Active.ID == first.ID || st.Active.Kind != "auto" {
		t.Fatalf("token harus berganti otomatis: %+v", st.Active)
	}
	if !st.Active.StartsAt.Equal(first.StartsAt.Add(15 * time.Minute)) {
		t.Fatalf("token baru mulai tepat di batas interval: %v", st.Active.StartsAt)
	}
	if st.Previous == nil || st.Previous.ID != first.ID {
		t.Fatal("token pertama harus dalam masa tenggang")
	}
	if _, err := s.Accept(ctx, first.Value); err != nil {
		t.Fatalf("token sebelumnya dalam tenggang harus diterima: %v", err)
	}
	clock.add(15 * time.Minute) // lewat tenggang (30:01)
	if _, err := s.Accept(ctx, first.Value); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("token lama lewat tenggang harus kedaluwarsa, dapat %v", err)
	}
	if len(store.rows) != 3 {
		t.Fatalf("harus ada 3 token (manual + 2 otomatis), ada %d", len(store.rows))
	}
}

func TestTokenSkipsIdleWindows(t *testing.T) {
	iv := 10
	s, store, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	clock.add(3*time.Hour + 4*time.Minute) // tidak ada yang membuka halaman 3 jam
	st, _ := s.State(ctx)
	want := first.StartsAt.Add(3 * time.Hour)
	if !st.Active.StartsAt.Equal(want) || !st.NextAt.Equal(want.Add(10*time.Minute)) {
		t.Fatalf("token mengikuti jadwal tetap: mulai %v berikut %v", st.Active.StartsAt, st.NextAt)
	}
	if len(store.rows) != 2 {
		t.Fatalf("jendela kosong tidak dibuatkan token: %d", len(store.rows))
	}
	if st.Previous != nil {
		t.Fatal("token lama sudah lewat tenggang")
	}
}

func TestTokenManualMode(t *testing.T) {
	iv := 0
	s, _, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	if first.EndsAt != nil {
		t.Fatal("mode manual tidak punya akhir")
	}
	clock.add(6 * time.Hour)
	st, _ := s.State(ctx)
	if st.Active.ID != first.ID || st.NextAt != nil {
		t.Fatal("mode manual tidak berganti sendiri")
	}
	second, _ := s.Create(ctx, uuid.Nil)
	if second.Value == first.Value {
		t.Fatal("token baru harus berbeda")
	}
	clock.add(14 * time.Minute)
	if _, err := s.Accept(ctx, first.Value); err != nil {
		t.Fatalf("tenggang mode manual 15 menit: %v", err)
	}
	clock.add(2 * time.Minute)
	if _, err := s.Accept(ctx, first.Value); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("lewat tenggang manual: %v", err)
	}
}

func TestTokenManualToAuto(t *testing.T) {
	iv := 0
	s, _, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	iv = 20 // admin mengubah setting ke otomatis
	clock.add(21 * time.Minute)
	st, _ := s.State(ctx)
	if st.Active.ID == first.ID {
		t.Fatal("token tanpa akhir berganti setelah interval baru berlaku")
	}
}

// Token yang sudah habis tetapi belum diganti otomatis (tidak ada yang
// membuka halaman) tidak boleh hidup lagi dengan masa tenggang baru saat
// tombol "Buat token" ditekan.
func TestTokenCreateDoesNotReviveExpired(t *testing.T) {
	iv := 15
	s, _, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	clock.add(40 * time.Minute) // habis 07:15, tenggang sampai 07:30
	second, err := s.Create(ctx, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Accept(ctx, first.Value); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("token lama yang sudah lewat tenggang harus kedaluwarsa, dapat %v", err)
	}
	st, _ := s.State(ctx)
	if st.Active == nil || st.Active.ID != second.ID || st.Previous != nil {
		t.Fatalf("hanya token baru yang berlaku: %+v", st)
	}
}

// Dalam masa tenggang asli, token lama tetap diterima sampai akhir tenggang
// aslinya, bukan dihitung ulang dari saat tombol ditekan.
func TestTokenCreateKeepsOriginalGrace(t *testing.T) {
	iv := 15
	s, _, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	clock.add(20 * time.Minute) // habis 07:15, tenggang sampai 07:30
	if _, err := s.Create(ctx, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Accept(ctx, first.Value); err != nil {
		t.Fatalf("masih dalam tenggang asli: %v", err)
	}
	clock.add(11 * time.Minute) // 07:31
	if _, err := s.Accept(ctx, first.Value); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("tenggang tidak boleh diperpanjang, dapat %v", err)
	}
}

func TestTokenRevoke(t *testing.T) {
	iv := 15
	s, _, clock := newTestTokenService(&iv)
	ctx := context.Background()
	first, _ := s.Create(ctx, uuid.Nil)
	clock.add(16 * time.Minute)
	st, _ := s.State(ctx)
	second := st.Active
	if err := s.Revoke(ctx); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{first.Value, second.Value} {
		if _, err := s.Accept(ctx, v); !errors.Is(err, ErrTokenInvalid) {
			t.Fatalf("token dicabut harus invalid, dapat %v", err)
		}
	}
	clock.add(time.Hour)
	if st, _ := s.State(ctx); st.Active != nil {
		t.Fatal("setelah dicabut tidak berganti otomatis sampai dibuat lagi")
	}
}

func TestTokenConcurrentRotationCreatesOne(t *testing.T) {
	iv := 5
	s, store, clock := newTestTokenService(&iv)
	ctx := context.Background()
	if _, err := s.Create(ctx, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	clock.add(6 * time.Minute)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = s.State(ctx) }()
	}
	wg.Wait()
	if len(store.rows) != 2 {
		t.Fatalf("pergantian bersamaan harus menghasilkan satu token, ada %d", len(store.rows))
	}
}

func TestTokenValueAlphabet(t *testing.T) {
	// Token tidak memakai huruf/angka yang mirip (0/O, 1/I/L).
	for i := 0; i < 200; i++ {
		v, err := newTokenValue("")
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(v, "0O1IL") || len(v) != 6 {
			t.Fatalf("token %q", v)
		}
	}
}
