package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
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
