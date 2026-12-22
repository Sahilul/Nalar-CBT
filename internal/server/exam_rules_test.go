package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nalar/internal/service"
)

func TestAnswerFilledImages(t *testing.T) {
	if !answerFilled(json.RawMessage(`{"text":"","images":["media/a.jpg"]}`)) {
		t.Error("esai yang hanya berisi foto harus dianggap terjawab")
	}
	if answerFilled(json.RawMessage(`{"text":" ","images":[]}`)) {
		t.Error("esai kosong tanpa foto dianggap terjawab")
	}
}

func TestSubmitOpenAt(t *testing.T) {
	start := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	if submitOpenAt(nil, 10) != nil || submitOpenAt(&start, 0) != nil {
		t.Fatal("tanpa mulai atau tanpa waktu minimal harus nil")
	}
	got := submitOpenAt(&start, 10)
	if got == nil || !got.Equal(start.Add(10*time.Minute)) {
		t.Fatalf("submitOpenAt = %v", got)
	}
}

func TestMinTimeMessage(t *testing.T) {
	open := time.Date(2026, 12, 3, 8, 10, 0, 0, time.Local)
	msg := minTimeMessage(open, open.Add(-7*time.Minute-30*time.Second))
	if msg != "Ujian baru bisa dikumpulkan pukul 08.10 (8 menit lagi)." {
		t.Fatalf("pesan = %q", msg)
	}
	if msg := minTimeMessage(open, open.Add(-10*time.Second)); !strings.Contains(msg, "(1 menit lagi)") {
		t.Fatalf("sisa kurang dari semenit harus 1 menit: %q", msg)
	}
}

// Submit otomatis hanya diterima bila waktu menurut server memang habis.
func TestTimeUp(t *testing.T) {
	deadline := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	running := service.Attempt{DeadlineAt: &deadline}
	for _, tc := range []struct {
		name string
		att  service.Attempt
		at   time.Duration
		want bool
	}{
		{"tenggat diperpanjang 10 menit", running, -10 * time.Minute, false},
		{"6 detik sebelum tenggat", running, -6 * time.Second, false},
		{"selisih jam HP 3 detik", running, -3 * time.Second, true},
		{"lewat tenggat", running, time.Second, true},
		{"dijeda pengawas", service.Attempt{DeadlineAt: &deadline, PausedAt: &deadline}, time.Minute, false},
		{"tanpa tenggat", service.Attempt{}, time.Minute, false},
	} {
		if got := timeUp(tc.att, deadline.Add(tc.at)); got != tc.want {
			t.Errorf("%s: timeUp = %v, mau %v", tc.name, got, tc.want)
		}
	}
}
