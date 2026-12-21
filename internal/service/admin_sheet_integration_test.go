package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"nalar/internal/testutil"
)

// Lembar administrasi dari database: ruang peserta di event, sesi peserta,
// kehadiran dari attempt, dan hitungan peserta tanpa ruang untuk kartu.
func TestIntegrationAdminSheets(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	var room, other, session uuid.UUID
	scan := func(dst *uuid.UUID, sql string, args ...any) {
		t.Helper()
		if err := f.pool.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	scan(&room, `INSERT INTO event_rooms (event_id, name) VALUES ($1, 'R01') RETURNING id`, f.eventID)
	scan(&session, `SELECT id FROM exam_sessions ORDER BY position LIMIT 1`)
	scan(&other, `INSERT INTO students (exam_no, name, password_hash, session_id) VALUES ('UJI-P002', 'Siswa dua', 'x', $1) RETURNING id`, session)
	testutil.MustExec(t, f.pool, `UPDATE students SET session_id = $1, photo_path = 'foto/a.jpg' WHERE id = $2`, session, f.student)
	testutil.MustExec(t, f.pool, `INSERT INTO group_members (group_id, student_id) VALUES ($1, $2), ($1, $3)`, f.groupID, f.student, other)
	testutil.MustExec(t, f.pool, `INSERT INTO event_room_members (room_id, student_id, seat_no) VALUES ($1, $2, 1)`, room, f.student)

	n, err := f.svc.CountStudentsWithoutRoom(ctx, f.eventID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("tanpa jadwal, peserta tanpa ruang = %d, mau 0", n)
	}

	sch := f.schedule(t, "Matematika", f.banks[0])
	if n, _ = f.svc.CountStudentsWithoutRoom(ctx, f.eventID); n != 1 {
		t.Fatalf("peserta tanpa ruang = %d, mau 1", n)
	}
	testutil.MustExec(t, f.pool, `INSERT INTO exam_attempts (schedule_id, student_id, status, started_at) VALUES ($1, $2, 'in_progress', now())`, sch, f.student)

	parts, err := f.svc.ListParticipants(ctx, f.eventID, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].RoomID != room || parts[0].PhotoPath != "foto/a.jpg" || parts[0].SeatNo != 1 {
		t.Fatalf("peserta kartu = %+v", parts)
	}

	sheets, err := f.svc.AdminSheets(ctx, f.eventID, nil, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 2 {
		t.Fatalf("jumlah lembar = %d, mau 2 (R01 dan tanpa ruang)", len(sheets))
	}
	r01, noRoom := sheets[0], sheets[1]
	if r01.RoomID != room || r01.SessionID != session || len(r01.Roster) != 1 || r01.PresentCount() != 1 {
		t.Fatalf("lembar R01 = %+v", r01)
	}
	if noRoom.RoomID != uuid.Nil || len(noRoom.Roster) != 1 || noRoom.Roster[0].ExamNo != "UJI-P002" || noRoom.Started() {
		t.Fatalf("lembar tanpa ruang = %+v", noRoom)
	}

	wrongDay := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if s, _ := f.svc.AdminSheets(ctx, f.eventID, &wrongDay, uuid.Nil, uuid.Nil); len(s) != 0 {
		t.Fatalf("saringan tanggal lain = %d lembar, mau 0", len(s))
	}
	if s, _ := f.svc.AdminSheets(ctx, f.eventID, nil, room, uuid.Nil); len(s) != 1 {
		t.Fatalf("saringan ruang = %d lembar, mau 1", len(s))
	}

	got, err := f.svc.SheetsByKeys(ctx, []SheetKey{noRoom.Key(), r01.Key(), {ScheduleID: uuid.New()}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].RoomID != uuid.Nil || got[1].RoomID != room {
		t.Fatalf("SheetsByKeys urutan = %+v", got)
	}

	dates, err := f.svc.ExamDates(ctx, f.eventID)
	if err != nil || len(dates) != 1 || dates[0].Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("tanggal ujian = %v, %v", dates, err)
	}
}
