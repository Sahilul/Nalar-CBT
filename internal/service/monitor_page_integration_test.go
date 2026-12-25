package service

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// monitorFixture: dua jadwal untuk grup yang sama. Jadwal a membuka Sesi 1
// dengan ulang otomatis (KKM 75, sekali ulang); jadwal b tertutup dan belum
// ada yang mulai.
type monitorFixture struct {
	a, b uuid.UUID
	ids  map[string]uuid.UUID
}

func seedMonitor(t *testing.T, pool *pgxpool.Pool) monitorFixture {
	t.Helper()
	ctx := context.Background()
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
		return v
	}
	f := monitorFixture{ids: map[string]uuid.UUID{}}
	event := id("INSERT INTO events (code, name) VALUES ('MON', 'Monitor') RETURNING id")
	ses1 := id("INSERT INTO exam_sessions (code, name) VALUES ('M1', 'Sesi Satu') RETURNING id")
	ses2 := id("INSERT INTO exam_sessions (code, name) VALUES ('M2', 'Sesi Dua') RETURNING id")
	room1 := id("INSERT INTO event_rooms (event_id, name) VALUES ($1, 'Ruang 1') RETURNING id", event)
	room2 := id("INSERT INTO event_rooms (event_id, name) VALUES ($1, 'Ruang 2') RETURNING id", event)
	group := id("INSERT INTO groups (name) VALUES ('Monitor') RETURNING id")
	f.a = id(`INSERT INTO exam_schedules (event_id, name, open_session_id, retake_enabled, kkm, max_retakes)
		VALUES ($1, 'A', $2, true, 75, 1) RETURNING id`, event, ses1)
	f.b = id("INSERT INTO exam_schedules (event_id, name) VALUES ($1, 'B') RETURNING id", event)
	testExec(t, pool, "INSERT INTO exam_schedule_groups (schedule_id, group_id) VALUES ($1, $3), ($2, $3)", f.a, f.b, group)

	for _, s := range []struct {
		name, status string
		session      uuid.UUID
		minutes      int // sisa waktu
		blur, try    int
		score        any
	}{
		{"Adi", "in_progress", ses1, 60, 0, 1, nil},
		{"Budi", "in_progress", ses1, 3, 0, 1, nil},
		{"Cici", "", ses1, 0, 0, 0, nil},
		{"Dedi", "", ses2, 0, 0, 0, nil},
		{"Eka", "graded", ses1, 1, 0, 1, 50},
		{"Fitri", "graded", ses1, 1, 0, 1, 80},
		{"Gita", "paused", ses1, 2, 3, 1, nil},
		{"Hana", "in_progress", ses1, 30, 2, 1, nil},
		{"Ika", "graded", ses1, 1, 0, 2, 50},
	} {
		sid := id("INSERT INTO students (exam_no, name, password_hash, session_id) VALUES ($1, $2, 'x', $3) RETURNING id",
			"MON-"+s.name, s.name, s.session)
		f.ids[s.name] = sid
		testExec(t, pool, "INSERT INTO group_members (group_id, student_id) VALUES ($1, $2)", group, sid)
		if s.status != "" {
			testExec(t, pool, `INSERT INTO exam_attempts (schedule_id, student_id, status, deadline_at, blur_count, try_no, score)
				VALUES ($1, $2, $3, now() + make_interval(mins => $4), $5, $6, $7)`, f.a, sid, s.status, s.minutes, s.blur, s.try, s.score)
		}
	}
	testExec(t, pool, "INSERT INTO event_room_members (room_id, student_id) VALUES ($1, $2)", room2, f.ids["Adi"])
	testExec(t, pool, "UPDATE exam_attempts SET room_id = $1 WHERE student_id = $2", room1, f.ids["Hana"])
	return f
}

func monitorNames(p MonitorPage) []string {
	out := []string{}
	for _, r := range p.Rows {
		out = append(out, r.StudentName)
	}
	return out
}

func TestIntegrationMonitorPage(t *testing.T) {
	pool := isolatedPool(t, "nalar_test_monitor")
	ctx := context.Background()
	f := seedMonitor(t, pool)
	s := NewMonitorService(pool)
	base := MonitorFilter{Schedules: []uuid.UUID{f.a}, Session: MonitorOpenSession, BlurLimit: 3, Page: 1, PerPage: 25}

	for _, tc := range []struct {
		name string
		edit func(*MonitorFilter)
		want []string
		page int
		tabs MonitorTabs
	}{
		{"urutan bawaan", func(*MonitorFilter) {},
			[]string{"Budi", "Eka", "Gita", "Hana", "Adi", "Cici", "Fitri", "Ika"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"halaman kedua", func(m *MonitorFilter) { m.PerPage, m.Page = 3, 2 },
			[]string{"Hana", "Adi", "Cici"}, 2, MonitorTabs{8, 3, 4, 1, 3}},
		{"melewati halaman terakhir", func(m *MonitorFilter) { m.PerPage, m.Page = 3, 99 },
			[]string{"Fitri", "Ika"}, 3, MonitorTabs{8, 3, 4, 1, 3}},
		{"tab perlu perhatian", func(m *MonitorFilter) { m.Tab = "attention" },
			[]string{"Budi", "Eka", "Gita"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"tab mengerjakan", func(m *MonitorFilter) { m.Tab = "running" },
			[]string{"Budi", "Gita", "Hana", "Adi"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"tab belum mulai", func(m *MonitorFilter) { m.Tab = "waiting" },
			[]string{"Cici"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"tab selesai", func(m *MonitorFilter) { m.Tab = "done" },
			[]string{"Eka", "Fitri", "Ika"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"cari nama", func(m *MonitorFilter) { m.Query = "HAN" },
			[]string{"Hana"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"cari nomor ujian", func(m *MonitorFilter) { m.Query = "mon-fit" },
			[]string{"Fitri"}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"tanda persen dicari apa adanya", func(m *MonitorFilter) { m.Query = "%" },
			[]string{}, 1, MonitorTabs{8, 3, 4, 1, 3}},
		{"keluar layar tanpa batas", func(m *MonitorFilter) { m.BlurLimit, m.Tab = 0, "attention" },
			[]string{"Budi", "Eka"}, 1, MonitorTabs{8, 2, 4, 1, 3}},
		{"semua sesi", func(m *MonitorFilter) { m.Session, m.Tab = "", "waiting" },
			[]string{"Cici", "Dedi"}, 1, MonitorTabs{9, 3, 4, 2, 3}},
		{"satu sesi", func(m *MonitorFilter) { m.Session = "Sesi Dua" },
			[]string{"Dedi"}, 1, MonitorTabs{1, 0, 0, 1, 0}},
		{"ruang dari pembagian event", func(m *MonitorFilter) { m.Room = "Ruang 2" },
			[]string{"Adi"}, 1, MonitorTabs{1, 0, 1, 0, 0}},
		{"ruang dari attempt", func(m *MonitorFilter) { m.Room = "Ruang 1" },
			[]string{"Hana"}, 1, MonitorTabs{1, 0, 1, 0, 0}},
		{"saringan peserta", func(m *MonitorFilter) { m.Students = []uuid.UUID{f.ids["Adi"], f.ids["Cici"]} },
			[]string{"Adi", "Cici"}, 1, MonitorTabs{2, 0, 1, 1, 0}},
		{"saringan peserta kosong", func(m *MonitorFilter) { m.Students = []uuid.UUID{} },
			[]string{}, 1, MonitorTabs{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			tc.edit(&m)
			got, err := s.Page(ctx, m)
			if err != nil {
				t.Fatal(err)
			}
			if names := monitorNames(got); !slices.Equal(names, tc.want) {
				t.Errorf("baris = %v, mau %v", names, tc.want)
			}
			if got.Page != tc.page || got.Tabs != tc.tabs {
				t.Errorf("halaman %d tab %+v, mau %d %+v", got.Page, got.Tabs, tc.page, tc.tabs)
			}
		})
	}

	got, err := s.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Cards[f.a]; c != (MonitorCounts{Attn: 3, Run: 2, Wait: 1, Done: 2}) || got.Total != 9 {
		t.Errorf("kartu = %+v total %d", c, got.Total)
	}
	if eka := got.Rows[1]; eka.RetakeState != "can_retake" || eka.Score == nil || *eka.Score != 50 || eka.SessionName != "Sesi Satu" {
		t.Errorf("baris Eka = %+v", eka)
	}
	if hana := got.Rows[3]; hana.RoomName != "Ruang 1" || hana.AttemptID == nil || hana.DeadlineAt == nil {
		t.Errorf("baris Hana = %+v", hana)
	}
	if cici := got.Rows[5]; cici.AttemptID != nil || cici.Status != "not_started" || cici.Score != nil {
		t.Errorf("baris Cici = %+v", cici)
	}
}

func TestIntegrationMonitorManySchedules(t *testing.T) {
	pool := isolatedPool(t, "nalar_test_monitor")
	ctx := context.Background()
	f := seedMonitor(t, pool)
	s := NewMonitorService(pool)
	both := []uuid.UUID{f.a, f.b}

	got, err := s.Page(ctx, MonitorFilter{Schedules: both, Only: f.b, Session: MonitorOpenSession, BlurLimit: 3, PerPage: 4})
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 18 || got.Matched != 9 || got.Tabs.Waiting != 9 || len(got.Rows) != 4 || got.Rows[0].ScheduleID != f.b {
		t.Errorf("saringan jadwal: %+v", got)
	}
	if got.Cards[f.a].Attn != 3 || got.Cards[f.b].Wait != 9 {
		t.Errorf("kartu = %+v", got.Cards)
	}
	counts, err := s.Counts(ctx, both, 3)
	if err != nil || counts[f.a] != got.Cards[f.a] || counts[f.b] != got.Cards[f.b] {
		t.Errorf("Counts = %+v err=%v, mau %+v", counts, err, got.Cards)
	}

	opts, err := s.Options(ctx, both, []uuid.UUID{f.ids["Adi"]})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opts.Rooms, []string{"Ruang 1", "Ruang 2"}) || !slices.Equal(opts.Sessions, []string{"Sesi Dua", "Sesi Satu"}) {
		t.Errorf("pilihan = %+v", opts)
	}
	if opts.Reach["all"] != 9 || opts.Reach[f.a.String()] != 9 || opts.Students != 1 {
		t.Errorf("jumlah peserta = %+v", opts)
	}
	ids, err := s.StudentIDs(ctx, both, nil)
	if err != nil || len(ids) != 9 {
		t.Errorf("StudentIDs = %d err=%v, mau 9", len(ids), err)
	}
	empty, err := s.Page(ctx, MonitorFilter{PerPage: 25})
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Errorf("tanpa jadwal: %+v err=%v", empty, err)
	}
}
