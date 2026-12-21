package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

func ts(h, m int) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Date(2026, 12, 21, h, m, 0, 0, time.UTC), Valid: true}
}

func TestSheetKeyRoundTrip(t *testing.T) {
	k := SheetKey{ScheduleID: uuid.New(), RoomID: uuid.New(), SessionID: uuid.Nil}
	got, err := ParseSheetKey(k.String())
	if err != nil || got != k {
		t.Fatalf("ParseSheetKey(%q) = %v, %v", k.String(), got, err)
	}
	for _, bad := range []string{"", "x:y:z", k.ScheduleID.String(), k.String() + ":" + uuid.NewString()} {
		if _, err := ParseSheetKey(bad); err == nil {
			t.Errorf("ParseSheetKey(%q) seharusnya gagal", bad)
		}
	}
}

// Lembar dikelompokkan per ruang dan sesi; peserta tanpa ruang di akhir;
// peserta urut kursi (kursi 0 terakhir) lalu nomor ujian.
func TestGroupRoster(t *testing.T) {
	sc := Schedule{ID: uuid.New(), EventID: uuid.New(), Name: "Matematika", EventName: "PAS", StartTime: "07:30"}
	roomA, roomB := uuid.New(), uuid.New()
	s1, s2 := uuid.New(), uuid.New()
	rows := []gen.ListAdminSheetRosterRow{
		{StudentID: uuid.New(), ExamNo: "P05", RoomID: uuid.Nil, SessionID: s1, SessionPosition: 1},
		{StudentID: uuid.New(), ExamNo: "P03", RoomID: roomB, RoomName: "R02", SessionID: s1, SessionPosition: 1, SeatNo: 0},
		{StudentID: uuid.New(), ExamNo: "P04", RoomID: roomB, RoomName: "R02", SessionID: s1, SessionPosition: 1, SeatNo: 2},
		{StudentID: uuid.New(), ExamNo: "P02", RoomID: roomA, RoomName: "R01", SessionID: s2, SessionPosition: 2},
		{StudentID: uuid.New(), ExamNo: "P01", RoomID: roomA, RoomName: "R01", SessionID: s1, SessionPosition: 1},
	}
	got := groupRoster(sc, rows)
	want := []struct {
		room    uuid.UUID
		session uuid.UUID
		nos     []string
	}{
		{roomA, s1, []string{"P01"}},
		{roomA, s2, []string{"P02"}},
		{roomB, s1, []string{"P04", "P03"}},
		{uuid.Nil, s1, []string{"P05"}},
	}
	if len(got) != len(want) {
		t.Fatalf("jumlah lembar = %d, mau %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.RoomID != w.room || g.SessionID != w.session || g.EventID != sc.EventID || g.ScheduleName != "Matematika" {
			t.Errorf("lembar %d = ruang %v sesi %v", i, g.RoomName, g.SessionID)
		}
		var nos []string
		for _, r := range g.Roster {
			nos = append(nos, r.ExamNo)
		}
		if len(nos) != len(w.nos) {
			t.Errorf("lembar %d peserta = %v, mau %v", i, nos, w.nos)
			continue
		}
		for j := range nos {
			if nos[j] != w.nos[j] {
				t.Errorf("lembar %d peserta = %v, mau %v", i, nos, w.nos)
				break
			}
		}
	}
}

// Hadir = sudah mulai. Jam selesai hanya diketahui bila semua yang hadir
// sudah mengumpulkan.
func TestSheetAttendanceAndTimes(t *testing.T) {
	sc := Schedule{ID: uuid.New()}
	room := uuid.New()
	rows := []gen.ListAdminSheetRosterRow{
		{ExamNo: "P03", RoomID: room, StartedAt: ts(7, 35), SubmittedAt: ts(9, 0)},
		{ExamNo: "P01", RoomID: room},
		{ExamNo: "P02", RoomID: room, StartedAt: ts(7, 31), SubmittedAt: ts(8, 50)},
	}
	sh := groupRoster(sc, rows)[0]
	if !sh.Started() || sh.PresentCount() != 2 {
		t.Fatalf("hadir = %d", sh.PresentCount())
	}
	if abs := sh.Absent(); len(abs) != 1 || abs[0].ExamNo != "P01" {
		t.Fatalf("tidak hadir = %+v", abs)
	}
	if f := sh.FirstStart(); f == nil || f.Hour() != 7 || f.Minute() != 31 {
		t.Fatalf("mulai = %v", f)
	}
	if l := sh.LastSubmit(); l == nil || l.Hour() != 9 || l.Minute() != 0 {
		t.Fatalf("selesai = %v", l)
	}

	rows[0].SubmittedAt = pgtype.Timestamptz{}
	if l := groupRoster(sc, rows)[0].LastSubmit(); l != nil {
		t.Fatalf("masih ada yang mengerjakan, selesai seharusnya nil, dapat %v", l)
	}

	empty := groupRoster(sc, []gen.ListAdminSheetRosterRow{{ExamNo: "P09", RoomID: room}})[0]
	if empty.Started() || empty.FirstStart() != nil || empty.LastSubmit() != nil {
		t.Fatal("lembar tanpa attempt seharusnya belum dimulai")
	}
}
