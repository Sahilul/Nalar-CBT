package service

import (
	"context"
	"errors"
	"strings"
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

// Nomor ujian disimpan huruf besar, dan nomor lama yang telanjur huruf kecil
// tetap bisa login dan ditemukan.
func TestStudentExamNoCase(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	svc, exams := NewStudentService(f.pool), &ExamService{}
	exams.q = svc.q

	id, _, err := svc.Create(ctx, StudentInput{ExamNo: " ipa001 ", Name: "Huruf kecil", Password: "abc123", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := svc.Get(ctx, id); err != nil || st.ExamNo != "IPA001" {
		t.Fatalf("tersimpan %q (%v), mau IPA001", st.ExamNo, err)
	}
	if _, _, err := svc.Create(ctx, StudentInput{ExamNo: "Ipa001", Name: "Kembar", IsActive: true}); err == nil {
		t.Fatal("nomor yang hanya beda huruf besar-kecil harus ditolak")
	}
	for _, old := range []string{"IPA001", "ipa001"} {
		testutil.MustExec(t, f.pool, "UPDATE students SET exam_no = $2 WHERE id = $1", id, old)
		for _, typed := range []string{"ipa001", " IPA001 "} {
			if _, err := exams.LoginParticipant(ctx, typed, "abc123"); err != nil {
				t.Fatalf("tersimpan %q, login %q: %v", old, typed, err)
			}
		}
		if ids, err := svc.IDsByExamNo(ctx, []string{"ipa001"}); err != nil || len(ids) != 1 {
			t.Fatalf("tersimpan %q: IDsByExamNo = %v (%v)", old, ids, err)
		}
		if m, err := svc.ExistingExamNos(ctx, []string{"IPA001"}); err != nil || !m["IPA001"] {
			t.Fatalf("tersimpan %q: ExistingExamNos = %v (%v)", old, m, err)
		}
		if m, err := svc.BriefByExamNo(ctx, []string{"IPA001"}); err != nil || m["IPA001"].ID != id {
			t.Fatalf("tersimpan %q: BriefByExamNo = %v (%v)", old, m, err)
		}
	}
}

// Peserta yang sudah mengerjakan ujian tidak bisa dihapus, dan pilihan lain
// dalam permintaan yang sama ikut batal.
func TestStudentDeleteKeepsResults(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	svc := NewStudentService(f.pool)
	idle, _, err := svc.Create(ctx, StudentInput{ExamNo: "UJI-P002", Name: "Belum ujian", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	sid := f.schedule(t, "Jadwal", f.banks[0])
	for _, status := range []string{"in_progress", "graded"} {
		f.attempt(t, sid, status)
		err := svc.Delete(ctx, []uuid.UUID{f.student, idle})
		if !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), "UJI-P001") || strings.Contains(err.Error(), "UJI-P002") {
			t.Fatalf("%s: err = %v, mau penolakan yang menyebut UJI-P001 saja", status, err)
		}
	}
	for _, id := range []uuid.UUID{f.student, idle} {
		if _, err := svc.Get(ctx, id); err != nil {
			t.Fatalf("peserta tidak boleh terhapus: %v", err)
		}
	}
	f.attempt(t, sid, "not_started")
	if err := svc.Delete(ctx, []uuid.UUID{f.student, idle}); err != nil {
		t.Fatalf("hapus peserta yang belum mengerjakan: %v", err)
	}
	if _, err := svc.Get(ctx, idle); !errors.Is(err, ErrNotFound) {
		t.Fatalf("peserta harus terhapus, dapat %v", err)
	}
}
