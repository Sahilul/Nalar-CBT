package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestSessionInput(t *testing.T) {
	if _, _, err := sessionInput(" ", "Sesi 1"); !errors.Is(err, ErrValidation) {
		t.Errorf("kode kosong harus ErrValidation, dapat %v", err)
	}
	if _, _, err := sessionInput("1", ""); !errors.Is(err, ErrValidation) {
		t.Errorf("nama kosong harus ErrValidation, dapat %v", err)
	}
	code, name, err := sessionInput(" S2 ", " Sesi 2 ")
	if err != nil || code != "S2" || name != "Sesi 2" {
		t.Errorf("sessionInput = %q %q %v", code, name, err)
	}
}

func TestDateOutsideEvent(t *testing.T) {
	day := func(d int) *time.Time { v := time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC); return &v }
	if msg := dateOutsideEvent(*day(5), day(2), day(10)); msg != "" {
		t.Errorf("tanggal di dalam rentang dianggap di luar: %s", msg)
	}
	if msg := dateOutsideEvent(*day(1), day(2), day(10)); msg == "" {
		t.Error("tanggal sebelum event harus ditolak")
	}
	if msg := dateOutsideEvent(*day(11), day(2), day(10)); msg == "" {
		t.Error("tanggal sesudah event harus ditolak")
	}
	if msg := dateOutsideEvent(*day(1), nil, nil); msg != "" {
		t.Error("event tanpa tanggal menerima tanggal apa pun")
	}
}

func TestEventDateOrder(t *testing.T) {
	d := func(v string) pgtype.Date { x, _ := optionalDate(v); return x }
	if err := eventDateOrder(d("2026-12-10"), d("2026-12-01")); !errors.Is(err, ErrValidation) {
		t.Errorf("selesai sebelum mulai harus ditolak, dapat %v", err)
	}
	if err := eventDateOrder(d("2026-12-01"), d("2026-12-01")); err != nil {
		t.Errorf("event satu hari harus diterima: %v", err)
	}
	if err := eventDateOrder(d(""), d("2026-12-01")); err != nil {
		t.Errorf("tanggal mulai kosong harus diterima: %v", err)
	}
}

func TestPlacementCanStart(t *testing.T) {
	s1, s2 := uuid.New(), uuid.New()
	cases := []struct {
		p    Placement
		want bool
	}{
		{Placement{SessionID: s1, OpenSessionID: s1}, true},
		{Placement{SessionID: s1, OpenSessionID: s2}, false},
		{Placement{SessionID: s1}, false},
		{Placement{}, false},
	}
	for i, c := range cases {
		if got := c.p.CanStart(); got != c.want {
			t.Errorf("kasus %d: CanStart = %v, mau %v", i, got, c.want)
		}
	}
}
