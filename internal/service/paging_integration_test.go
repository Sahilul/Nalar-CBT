package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
	"nalar/internal/testutil"
)

// Perangkat dengan jam terakhir yang sama tetap tampil tepat sekali di semua
// halaman, dan pencarian menemukan perangkat di luar halaman pertama.
func TestDeviceListPaging(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	testutil.MustExec(t, f.pool, `INSERT INTO students (exam_no, name, password_hash)
		SELECT 'UJI-D' || lpad(i::text, 3, '0'), 'Pemilik ' || i, 'x' FROM generate_series(1, 60) i`)
	testutil.MustExec(t, f.pool, `INSERT INTO devices (student_id, device_id, verified, last_seen_at)
		SELECT id, 'dev-' || exam_no, right(exam_no, 1) = '0', '2026-12-10 08:00+07' FROM students WHERE exam_no LIKE 'UJI-D%'`)
	svc := NewDeviceService(gen.New(f.pool))

	seen := map[uuid.UUID]bool{}
	for page := 1; page <= 3; page++ {
		rows, total, err := svc.List(ctx, DeviceFilter{}, page, 25)
		if err != nil || total != 60 {
			t.Fatalf("halaman %d: total %d (%v), mau 60", page, total, err)
		}
		for _, r := range rows {
			seen[r.ID] = true
		}
	}
	if len(seen) != 60 {
		t.Fatalf("tiga halaman memuat %d perangkat berbeda, mau 60", len(seen))
	}

	for _, q := range []string{"uji-d057", "pemilik 57"} {
		rows, total, err := svc.List(ctx, DeviceFilter{Q: q}, 1, 25)
		if err != nil || total != 1 || len(rows) != 1 || rows[0].ExamNo != "UJI-D057" {
			t.Fatalf("cari %q: %d dari %d (%v)", q, len(rows), total, err)
		}
	}
	for verified, want := range map[bool]int64{true: 6, false: 54} {
		_, total, err := svc.List(ctx, DeviceFilter{Verified: &verified}, 1, 25)
		if err != nil || total != want {
			t.Fatalf("terverifikasi=%v: %d (%v), mau %d", verified, total, err, want)
		}
	}
}

// Calon anggota group: semua yang belum jadi anggota terjangkau lewat halaman,
// anggota lama tidak ikut.
func TestStudentListNotInGroup(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	testutil.MustExec(t, f.pool, `INSERT INTO students (exam_no, name, password_hash)
		SELECT 'UJI-G' || lpad(i::text, 3, '0'), 'Nama sama', 'x' FROM generate_series(1, 160) i`)
	testutil.MustExec(t, f.pool, `INSERT INTO group_members (group_id, student_id)
		SELECT $1, id FROM students WHERE exam_no BETWEEN 'UJI-G001' AND 'UJI-G030'`, f.groupID)
	svc := NewStudentService(f.pool)

	seen := map[string]bool{}
	for page := 1; page <= 3; page++ {
		rows, total, err := svc.List(ctx, StudentFilter{Q: "nama sama", NotGroupID: f.groupID.String()}, page, 50)
		if err != nil || total != 130 {
			t.Fatalf("halaman %d: total %d (%v), mau 130", page, total, err)
		}
		for _, r := range rows {
			if r.ExamNo <= "UJI-G030" {
				t.Fatalf("%s sudah anggota tapi masih ditawarkan", r.ExamNo)
			}
			seen[r.ExamNo] = true
		}
	}
	if len(seen) != 130 {
		t.Fatalf("tiga halaman memuat %d peserta berbeda, mau 130", len(seen))
	}
}
