package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db"
	"nalar/internal/testutil"
)

// eventFixture menyiapkan event, tiga bank soal, satu group, dan satu
// peserta di database test.
type eventFixture struct {
	pool    *pgxpool.Pool
	svc     *EventService
	eventID uuid.UUID
	banks   [3]uuid.UUID
	groupID uuid.UUID
	student uuid.UUID
}

func newEventFixture(t *testing.T) *eventFixture {
	t.Helper()
	pool := testutil.NewPool(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	f := &eventFixture{pool: pool, svc: NewEventService(pool)}
	var err error
	f.eventID, err = f.svc.CreateEvent(ctx, EventInput{Code: "UJI-EV1", Name: "PAS", StartsOn: "2026-12-01", EndsOn: "2026-12-31", IsActive: true})
	if err != nil {
		t.Fatalf("buat event: %v", err)
	}
	var subject, user uuid.UUID
	q := func(dst *uuid.UUID, sql string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	q(&subject, `INSERT INTO subjects (code, name) VALUES ('UJI-MTK', 'Matematika uji') RETURNING id`)
	q(&user, `INSERT INTO users (username, name, password_hash, role_id) VALUES ('uji_event', 'Guru uji', 'x', (SELECT id FROM roles ORDER BY id LIMIT 1)) RETURNING id`)
	for i, code := range []string{"UJI-B1", "UJI-B2", "UJI-B3"} {
		q(&f.banks[i], `INSERT INTO question_banks (code, name, subject_id, author_id) VALUES ($1, $1, $2, $3) RETURNING id`, code, subject, user)
	}
	q(&f.groupID, `INSERT INTO groups (name) VALUES ('UJI X-1') RETURNING id`)
	q(&f.student, `INSERT INTO students (exam_no, name, password_hash) VALUES ('UJI-P001', 'Siswa uji', 'x') RETURNING id`)
	return f
}

func (f *eventFixture) schedule(t *testing.T, name string, bank uuid.UUID) uuid.UUID {
	t.Helper()
	id, err := f.svc.CreateSchedule(context.Background(), f.input(name, bank))
	if err != nil {
		t.Fatalf("buat jadwal: %v", err)
	}
	return id
}

func (f *eventFixture) input(name string, bank uuid.UUID) ScheduleInput {
	return ScheduleInput{
		EventID: f.eventID.String(), ExamDate: "2026-12-10", StartTime: "07:30", Name: name,
		DurationMin: 90, BankID: bank.String(), GroupIDs: []string{f.groupID.String()},
	}
}

func (f *eventFixture) attempt(t *testing.T, scheduleID uuid.UUID, status string) {
	t.Helper()
	testutil.MustExec(t, f.pool, `INSERT INTO exam_attempts (schedule_id, student_id, status) VALUES ($1, $2, $3)
		ON CONFLICT (schedule_id, student_id) DO UPDATE SET status = EXCLUDED.status`, scheduleID, f.student, status)
}

func (f *eventFixture) partBanks(t *testing.T, scheduleID uuid.UUID) []uuid.UUID {
	t.Helper()
	parts, err := f.svc.ListParts(context.Background(), scheduleID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.BankID)
	}
	return out
}

// M2, M3: simpan jadwal lama multi-bank tanpa mengganti bank mempertahankan
// semua part dan transition_sec; ganti bank ditolak bila sudah dikerjakan.
func TestIntegrationUpdateScheduleParts(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	sid := f.schedule(t, "Jadwal A", f.banks[0])
	testutil.MustExec(t, f.pool, `INSERT INTO exam_schedule_parts (schedule_id, bank_id, position, weight) VALUES ($1, $2, 2, 1)`, sid, f.banks[1])

	in := f.input("Jadwal A (ubah)", f.banks[0])
	in.TransitionSec = 30
	if err := f.svc.UpdateSchedule(ctx, sid, in); err != nil {
		t.Fatalf("ubah nama: %v", err)
	}
	if got := f.partBanks(t, sid); len(got) != 2 {
		t.Fatalf("bank ke-2 harus tetap ada, part = %v", got)
	}
	sc, _ := f.svc.GetSchedule(ctx, sid)
	if sc.TransitionSec != 30 || sc.Name != "Jadwal A (ubah)" {
		t.Fatalf("transition_sec/nama tidak tersimpan: %d %q", sc.TransitionSec, sc.Name)
	}

	// Belum dikerjakan (hanya not_started): bank boleh diganti.
	f.attempt(t, sid, "not_started")
	if err := f.svc.UpdateSchedule(ctx, sid, f.input("Jadwal A", f.banks[2])); err != nil {
		t.Fatalf("ganti bank sebelum dikerjakan: %v", err)
	}
	if got := f.partBanks(t, sid); len(got) != 1 || got[0] != f.banks[2] {
		t.Fatalf("bank harus diganti satu bank B3, part = %v", got)
	}

	// Sudah dikerjakan: ganti bank ditolak, ubah lain tetap boleh.
	f.attempt(t, sid, "in_progress")
	if err := f.svc.UpdateSchedule(ctx, sid, f.input("Jadwal A", f.banks[0])); !errors.Is(err, ErrValidation) {
		t.Fatalf("ganti bank setelah dikerjakan harus ditolak, dapat %v", err)
	}
	if got := f.partBanks(t, sid); len(got) != 1 || got[0] != f.banks[2] {
		t.Fatalf("bank tidak boleh berubah, part = %v", got)
	}
	if err := f.svc.UpdateSchedule(ctx, sid, f.input("Jadwal A baru", f.banks[2])); err != nil {
		t.Fatalf("ubah nama dengan bank sama harus boleh: %v", err)
	}
}

// M4, M5: hapus jadwal dan event ditolak bila ada yang sudah dikerjakan.
func TestIntegrationDeleteWithWork(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	busy := f.schedule(t, "Sudah dikerjakan", f.banks[0])
	idle := f.schedule(t, "Belum dikerjakan", f.banks[1])
	f.attempt(t, busy, "submitted")

	if err := f.svc.DeleteSchedules(ctx, []uuid.UUID{busy, idle}); !errors.Is(err, ErrValidation) {
		t.Fatalf("hapus jadwal yang sudah dikerjakan harus ditolak, dapat %v", err)
	}
	if _, err := f.svc.GetSchedule(ctx, idle); err != nil {
		t.Fatalf("tidak ada jadwal yang boleh terhapus: %v", err)
	}
	if err := f.svc.DeleteEvents(ctx, []uuid.UUID{f.eventID}); !errors.Is(err, ErrValidation) {
		t.Fatalf("hapus event dengan jadwal yang sudah dikerjakan harus ditolak, dapat %v", err)
	}
	if _, err := f.svc.GetEvent(ctx, f.eventID); err != nil {
		t.Fatalf("event tidak boleh terhapus: %v", err)
	}

	if err := f.svc.DeleteSchedules(ctx, []uuid.UUID{idle}); err != nil {
		t.Fatalf("hapus jadwal yang belum dikerjakan: %v", err)
	}
	f.attempt(t, busy, "not_started")
	if err := f.svc.DeleteEvents(ctx, []uuid.UUID{f.eventID}); err != nil {
		t.Fatalf("hapus event tanpa jadwal yang dikerjakan: %v", err)
	}
	if _, err := f.svc.GetEvent(ctx, f.eventID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("event harus terhapus, dapat %v", err)
	}
}

// M5: tanggal selesai event sebelum tanggal mulai ditolak.
func TestIntegrationEventDateOrder(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	_, err := f.svc.CreateEvent(ctx, EventInput{Code: "UJI-EV2", Name: "X", StartsOn: "2026-12-10", EndsOn: "2026-12-01"})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("buat event dengan tanggal terbalik harus ditolak, dapat %v", err)
	}
	err = f.svc.UpdateEvent(ctx, f.eventID, EventInput{Code: "UJI-EV1", Name: "PAS", StartsOn: "2026-12-31", EndsOn: "2026-12-01"})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("ubah event dengan tanggal terbalik harus ditolak, dapat %v", err)
	}
}

// Satu peserta hanya di satu ruang per event; menambahkannya ke ruang lain
// memindahkannya, dan ruang pada event lain tidak tersentuh.
func TestIntegrationRoomMembersMove(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	other, err := f.svc.CreateEvent(ctx, EventInput{Code: "UJI-EV2", Name: "PTS", StartsOn: "2026-12-01", EndsOn: "2026-12-31", IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	room := func(event uuid.UUID, name string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := f.pool.QueryRow(ctx, `INSERT INTO event_rooms (event_id, name) VALUES ($1, $2) RETURNING id`, event, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	r1, r2, rx := room(f.eventID, "R1"), room(f.eventID, "R2"), room(other, "R1")
	add := func(id uuid.UUID, nos []string, want RoomAddResult) {
		t.Helper()
		got, err := f.svc.AddRoomMembersByExamNo(ctx, id, nos)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("tambah %v = %+v (%v), mau %+v", nos, got, err, want)
		}
	}
	count := func(id uuid.UUID, want int) {
		t.Helper()
		rows, err := f.svc.ListRoomMembers(ctx, id)
		if err != nil || len(rows) != want {
			t.Fatalf("isi ruang = %d (%v), mau %d", len(rows), err, want)
		}
	}
	add(rx, []string{"UJI-P001"}, RoomAddResult{Added: 1})
	add(r1, []string{"uji-p001", "UJI-P001", "TAK-ADA"}, RoomAddResult{Added: 1, Missing: []string{"TAK-ADA"}})
	add(r1, []string{"UJI-P001"}, RoomAddResult{})
	add(r2, []string{"UJI-P001"}, RoomAddResult{Added: 1, Moved: 1})
	count(r1, 0)
	count(r2, 1)
	count(rx, 1)
	here, from, err := f.svc.RoomsOfStudents(ctx, r1, []uuid.UUID{f.student})
	if err != nil || len(here) != 0 || from[f.student] != "R2" {
		t.Fatalf("penempatan dari R1 = %v %v (%v), mau R2", here, from, err)
	}
	if here, from, err = f.svc.RoomsOfStudents(ctx, r2, []uuid.UUID{f.student}); err != nil || !here[f.student] || len(from) != 0 {
		t.Fatalf("penempatan dari R2 = %v %v (%v), mau di ruang ini", here, from, err)
	}
	if got, err := f.svc.AddRoomMembers(ctx, r1, []uuid.UUID{f.student}); err != nil || got.Added != 1 || got.Moved != 1 {
		t.Fatalf("pindah lewat id = %+v (%v)", got, err)
	}
	if got, err := f.svc.AddRoomMembers(ctx, r2, []uuid.UUID{f.student}); err != nil || got.Moved != 1 {
		t.Fatalf("pindah kembali = %+v (%v)", got, err)
	}
	if err := f.svc.RemoveRoomMembers(ctx, r2, []uuid.UUID{f.student}); err != nil {
		t.Fatal(err)
	}
	count(r2, 0)
	count(rx, 1)
}

// Group yang masih dipakai jadwal hari ini atau mendatang, sedang dikerjakan,
// atau punya sub-group di luar pilihan tidak bisa dihapus.
func TestIntegrationDeleteGroups(t *testing.T) {
	f := newEventFixture(t)
	ctx := context.Background()
	svc := NewMasterService(f.pool)
	child, err := svc.CreateGroup(ctx, f.groupID.String(), "UJI X-1 A")
	if err != nil {
		t.Fatal(err)
	}
	refuse := func(why string, ids ...uuid.UUID) {
		t.Helper()
		if err := svc.DeleteGroups(ctx, ids); !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), why) {
			t.Fatalf("err = %v, mau penolakan berisi %q", err, why)
		}
		var n int
		if err := f.pool.QueryRow(ctx, "SELECT count(*) FROM groups WHERE id = ANY($1)", ids).Scan(&n); err != nil || n != len(ids) {
			t.Fatalf("group tersisa = %d (%v), mau %d", n, err, len(ids))
		}
	}
	refuse("UJI X-1 masih punya sub-group", f.groupID)

	sid := f.schedule(t, "Matematika uji", f.banks[0])
	setDate := func(days int) {
		testutil.MustExec(t, f.pool, "UPDATE exam_schedules SET exam_date = $2::date + $3::int WHERE id = $1", sid, Today(), days)
	}
	setDate(0)
	refuse("Matematika uji", f.groupID, child)
	setDate(3)
	refuse("Matematika uji", f.groupID, child)
	setDate(-1)
	f.attempt(t, sid, "in_progress")
	refuse("Matematika uji", f.groupID, child)

	f.attempt(t, sid, "graded")
	if err := svc.DeleteGroups(ctx, []uuid.UUID{f.groupID, child}); err != nil {
		t.Fatalf("group dengan jadwal yang sudah lewat harus bisa dihapus: %v", err)
	}
	if _, err := f.svc.GetSchedule(ctx, sid); err != nil {
		t.Fatalf("jadwal lama harus tetap ada: %v", err)
	}
}
