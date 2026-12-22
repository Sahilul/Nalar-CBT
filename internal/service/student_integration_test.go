package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/testutil"
)

// Password peserta tersimpan seperti yang diisi, bisa dipakai login, tercetak
// di kartu, dan hanya berubah bila form Ubah diisi.
func TestStudentPassword(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	svc, exams := NewStudentService(f.pool), &ExamService{}
	exams.q = svc.q

	login := func(no, pass string, want bool) {
		t.Helper()
		if _, err := exams.LoginParticipant(ctx, no, pass); (err == nil) != want {
			t.Fatalf("login %s dengan %q: err = %v, mau berhasil = %v", no, pass, err, want)
		}
	}
	stored := func(id uuid.UUID, want string) {
		t.Helper()
		st, err := svc.Get(ctx, id)
		if err != nil || st.Password != want {
			t.Fatalf("password tersimpan = %q (%v), mau %q", st.Password, err, want)
		}
	}

	own := StudentInput{ExamNo: "UJI-PW1", Name: "Isi sendiri", Password: " 012345 ", IsActive: true}
	id, _, err := svc.Create(ctx, own)
	if err != nil {
		t.Fatal(err)
	}
	stored(id, "012345")
	login("UJI-PW1", "012345", true)

	blank, plain, err := svc.Create(ctx, StudentInput{ExamNo: "UJI-PW2", Name: "Kosong", Password: "  ", IsActive: true})
	if err != nil || plain != "nalar123" {
		t.Fatalf("password bawaan = %q (%v)", plain, err)
	}
	stored(blank, "nalar123")
	login("UJI-PW2", "nalar123", true)

	own.Name, own.Password = "Ganti nama", ""
	if err := svc.Update(ctx, id, own); err != nil {
		t.Fatal(err)
	}
	stored(id, "012345")
	login("UJI-PW1", "012345", true)

	own.Password = "baru77"
	if err := svc.Update(ctx, id, own); err != nil {
		t.Fatal(err)
	}
	stored(id, "baru77")
	login("UJI-PW1", "baru77", true)
	login("UJI-PW1", "012345", false)

	// Peserta lama: hash ada, password terbaca belum ada.
	stored(f.student, "")

	var room uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO event_rooms (event_id, name) VALUES ($1, 'R01') RETURNING id`, f.eventID).Scan(&room); err != nil {
		t.Fatal(err)
	}
	testutil.MustExec(t, f.pool, `INSERT INTO event_room_members (room_id, student_id, seat_no) VALUES ($1, $2, 1)`, room, id)
	for range 2 {
		parts, err := f.svc.ListParticipants(ctx, f.eventID, uuid.Nil, uuid.Nil)
		if err != nil || len(parts) != 1 || parts[0].Password != "baru77" {
			t.Fatalf("data kartu = %+v (%v)", parts, err)
		}
	}
	login("UJI-PW1", "baru77", true)
}
