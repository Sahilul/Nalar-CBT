package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// MonitorOpenSession adalah saringan sesi bawaan: peserta sesi lain yang
// belum mulai disembunyikan pada jadwal yang sedang membuka satu sesi.
const MonitorOpenSession = "open"

// MonitorFilter menentukan satu halaman Monitor.
type MonitorFilter struct {
	Schedules []uuid.UUID
	// Only mempersempit tab dan tabel ke satu jadwal; kartu jadwal tetap semua.
	Only uuid.UUID
	// Students nil berarti tanpa saringan jurusan/grup.
	Students []uuid.UUID
	Room     string
	Session  string // MonitorOpenSession, nama sesi, atau "" untuk semua
	Tab      string // attention, running, waiting, done; selain itu semua
	Query    string
	// BlurLimit 0 berarti keluar layar tidak dibatasi.
	BlurLimit int
	Page      int
	PerPage   int
}

// MonitorCounts adalah isi kartu satu jadwal. Tiap peserta dihitung sekali;
// yang perlu perhatian tidak ikut di hitungan lain.
type MonitorCounts struct {
	Attn int `json:"attn"`
	Run  int `json:"run"`
	Wait int `json:"wait"`
	Done int `json:"done"`
}

// MonitorTabs adalah angka di tab. Peserta yang perlu perhatian juga ikut di
// tab statusnya.
type MonitorTabs struct {
	All       int `json:"all"`
	Attention int `json:"attention"`
	Running   int `json:"running"`
	Waiting   int `json:"waiting"`
	Done      int `json:"done"`
}

// MonitorPage adalah satu halaman Monitor.
type MonitorPage struct {
	Rows    []MonitorRow
	Page    int
	Matched int // baris yang cocok di semua halaman
	Total   int // peserta sebelum disaring ruang, sesi, tab, dan pencarian
	Tabs    MonitorTabs
	Cards   map[uuid.UUID]MonitorCounts
}

// MonitorOptions adalah pilihan saringan dan jumlah peserta tanpa hitungan
// ganda. Jarang berubah, jadi dibaca terpisah dari halaman.
type MonitorOptions struct {
	Rooms    []string `json:"rooms"`
	Sessions []string `json:"sessions"`
	// Reach adalah penerima pesan per jadwal; kunci "all" untuk semua jadwal.
	Reach map[string]int `json:"reach"`
	// Students adalah peserta yang lolos saringan jurusan/grup.
	Students int `json:"students"`
}

// Jadwal disaring di sini saja. Menyaring exam_schedules sekali lagi membuat
// Postgres mengira barisnya sedikit, lalu mencari peserta satu per satu.
const monitorMembersSQL = `
WITH members AS (
    SELECT sg.schedule_id, gm.student_id
    FROM exam_schedule_groups sg
    JOIN group_members gm ON gm.group_id = sg.group_id
    WHERE sg.schedule_id = ANY(@schedules::uuid[])
    UNION
    SELECT schedule_id, student_id FROM exam_attempts WHERE schedule_id = ANY(@schedules::uuid[])
)`

// monitorEntriesSQL dipakai hitungan dan isi tabel, supaya angka di tab selalu
// cocok dengan barisnya. Aturan attn sama dengan needsAttention di pages.js;
// syarat ulang otomatis sama dengan attempt.RetakeState.
const monitorEntriesSQL = monitorMembersSQL + `, entries AS (
    SELECT m.schedule_id, m.student_id, s.exam_no, s.name, a.deadline_at, st.status, st.running, st.done,
           (NOT st.done AND (COALESCE(a.blocked, false) OR st.status = 'blocked')
            OR st.status = 'graded' AND sch.retake_enabled AND NOT a.retake_stopped
               AND a.score + 1e-9 < sch.kkm
               AND (sch.max_retakes <= 0 OR sch.max_retakes >= GREATEST(a.try_no, 1))
            OR st.running AND @blur_limit::int > 0 AND a.blur_count >= @blur_limit::int
            OR st.running AND st.status <> 'paused' AND a.deadline_at < now() + interval '5 minutes'
           ) IS TRUE AS attn,
           CASE @session::text
               WHEN '' THEN true
               WHEN 'open' THEN sch.open_session_id IS NULL OR st.status <> 'not_started'
                   OR COALESCE(COALESCE(a.session_id, s.session_id) = sch.open_session_id, false)
               ELSE COALESCE(a.session_id, s.session_id) IN (SELECT id FROM exam_sessions WHERE name = @session::text)
           END AS in_session,
           CASE WHEN @room::text = '' THEN true
               ELSE (SELECT r.name FROM event_rooms r WHERE r.id = COALESCE(
                   a.room_id,
                   (SELECT rm.room_id FROM event_room_members rm
                    JOIN event_rooms er ON er.id = rm.room_id
                    WHERE rm.student_id = s.id AND er.event_id = sch.event_id
                    ORDER BY er.name LIMIT 1),
                   sch.room_id)) IS NOT DISTINCT FROM @room::text
           END AS in_room
    FROM members m
    JOIN exam_schedules sch ON sch.id = m.schedule_id
    JOIN students s ON s.id = m.student_id
    LEFT JOIN exam_attempts a ON a.schedule_id = m.schedule_id AND a.student_id = m.student_id
    CROSS JOIN LATERAL (
        SELECT COALESCE(a.status, 'not_started')::text AS status,
               COALESCE(a.status IN ('in_progress', 'paused', 'transition', 'blocked'), false) AS running,
               COALESCE(a.status IN ('submitted', 'graded'), false) AS done
    ) st
    WHERE @students::uuid[] IS NULL OR m.student_id = ANY(@students::uuid[])
), shown AS (
    SELECT *, in_session AND in_room AS in_base,
           CASE @tab::text
               WHEN 'attention' THEN attn
               WHEN 'running' THEN running
               WHEN 'waiting' THEN status = 'not_started'
               WHEN 'done' THEN done
               ELSE true
           END AND (@q::text = '' OR position(lower(@q::text) IN lower(name)) > 0
                    OR position(lower(@q::text) IN lower(exam_no)) > 0) AS matched
    FROM entries
)`

const monitorCountsSQL = monitorEntriesSQL + `
SELECT schedule_id, count(*)::int,
       count(*) FILTER (WHERE in_session AND attn)::int,
       count(*) FILTER (WHERE in_session AND running AND NOT attn)::int,
       count(*) FILTER (WHERE in_session AND status = 'not_started' AND NOT attn)::int,
       count(*) FILTER (WHERE in_session AND done AND NOT attn)::int,
       count(*) FILTER (WHERE in_base)::int,
       count(*) FILTER (WHERE in_base AND attn)::int,
       count(*) FILTER (WHERE in_base AND running)::int,
       count(*) FILTER (WHERE in_base AND status = 'not_started')::int,
       count(*) FILTER (WHERE in_base AND done)::int,
       count(*) FILTER (WHERE in_base AND matched)::int
FROM shown GROUP BY schedule_id`

const monitorRowsSQL = monitorEntriesSQL + `, picked AS (
    SELECT schedule_id, student_id, status, name, exam_no,
           CASE WHEN attn THEN 0 WHEN running THEN 1 WHEN status = 'not_started' THEN 2 ELSE 3 END AS rank,
           CASE WHEN running AND status <> 'paused' THEN deadline_at END AS ends_at
    FROM shown WHERE in_base AND matched
    ORDER BY rank, ends_at NULLS LAST, name, exam_no, schedule_id
    LIMIT @per_page::int OFFSET @skip::int
)
SELECT p.schedule_id,
       (SELECT count(*) FROM exam_schedule_parts x WHERE x.schedule_id = p.schedule_id)::int,
       a.id, p.student_id, p.exam_no, p.name, COALESCE(r.name, ''), ses.id, COALESCE(ses.name, ''), p.status,
       COALESCE(a.current_part, 0)::int, COALESCE(a.blur_count, 0)::int, COALESCE(a.blocked, false),
       a.score::float8, a.started_at, a.deadline_at, a.submitted_at, a.updated_at,
       COALESCE(a.try_no, 1)::int, COALESCE(a.retake_stopped, false),
       sch.retake_enabled, sch.kkm, sch.max_retakes::int,
       EXISTS (SELECT 1 FROM ai_grading_jobs j WHERE j.attempt_id = a.id AND j.status IN ('queued', 'running'))
FROM picked p
JOIN exam_schedules sch ON sch.id = p.schedule_id
JOIN students s ON s.id = p.student_id
LEFT JOIN exam_attempts a ON a.schedule_id = p.schedule_id AND a.student_id = p.student_id
LEFT JOIN event_rooms r ON r.id = COALESCE(
    a.room_id,
    (SELECT rm.room_id FROM event_room_members rm
     JOIN event_rooms er ON er.id = rm.room_id
     WHERE rm.student_id = p.student_id AND er.event_id = sch.event_id
     ORDER BY er.name LIMIT 1),
    sch.room_id)
LEFT JOIN exam_sessions ses ON ses.id = COALESCE(a.session_id, s.session_id)
ORDER BY p.rank, p.ends_at NULLS LAST, p.name, p.exam_no, p.schedule_id`

func (f MonitorFilter) args() pgx.NamedArgs {
	return pgx.NamedArgs{
		"schedules": f.Schedules, "students": f.Students, "blur_limit": f.BlurLimit,
		"room": f.Room, "session": f.Session, "tab": f.Tab, "q": f.Query,
	}
}

// Page membaca satu halaman Monitor beserta angka tab dan kartu jadwal.
// Halaman yang melewati akhir daftar diganti halaman terakhir.
func (s *MonitorService) Page(ctx context.Context, f MonitorFilter) (MonitorPage, error) {
	out := MonitorPage{Rows: []MonitorRow{}, Page: 1, Cards: map[uuid.UUID]MonitorCounts{}}
	if len(f.Schedules) == 0 {
		return out, nil
	}
	if err := s.countPage(ctx, f, &out); err != nil {
		return out, err
	}
	if out.Matched == 0 || f.PerPage < 1 {
		return out, nil
	}
	last := (out.Matched + f.PerPage - 1) / f.PerPage
	out.Page = min(max(f.Page, 1), last)

	args := f.args()
	if f.Only != uuid.Nil {
		args["schedules"] = []uuid.UUID{f.Only}
	}
	args["per_page"], args["skip"] = f.PerPage, (out.Page-1)*f.PerPage
	rows, err := s.pool.Query(ctx, monitorRowsSQL, args)
	if err != nil {
		return out, err
	}
	out.Rows, err = pgx.CollectRows(rows, scanMonitorRow)
	return out, err
}

func (s *MonitorService) countPage(ctx context.Context, f MonitorFilter, out *MonitorPage) error {
	rows, err := s.pool.Query(ctx, monitorCountsSQL, f.args())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var total, matched int
		var c MonitorCounts
		var t MonitorTabs
		if err := rows.Scan(&id, &total, &c.Attn, &c.Run, &c.Wait, &c.Done,
			&t.All, &t.Attention, &t.Running, &t.Waiting, &t.Done, &matched); err != nil {
			return err
		}
		out.Cards[id] = c
		out.Total += total
		if f.Only != uuid.Nil && f.Only != id {
			continue
		}
		out.Matched += matched
		out.Tabs.All += t.All
		out.Tabs.Attention += t.Attention
		out.Tabs.Running += t.Running
		out.Tabs.Waiting += t.Waiting
		out.Tabs.Done += t.Done
	}
	return rows.Err()
}

func scanMonitorRow(row pgx.CollectableRow) (MonitorRow, error) {
	var r MonitorRow
	var stopped, retake bool
	var kkm pgtype.Numeric
	var maxRetakes int32
	err := row.Scan(&r.ScheduleID, &r.PartTotal, &r.AttemptID, &r.StudentID, &r.ExamNo, &r.StudentName,
		&r.RoomName, &r.SessionID, &r.SessionName, &r.Status, &r.CurrentPart, &r.BlurCount, &r.Blocked,
		&r.Score, &r.StartedAt, &r.DeadlineAt, &r.SubmittedAt, &r.UpdatedAt,
		&r.TryNo, &stopped, &retake, &kkm, &maxRetakes, &r.AIPending)
	r.RetakeState = monitorRetake(retake, kkm, maxRetakes, r.Status, r.Score, r.TryNo, stopped)
	return r, err
}

// Counts menghitung peserta tiap jadwal dengan saringan sesi bawaan Monitor.
func (s *MonitorService) Counts(ctx context.Context, schedules []uuid.UUID, blurLimit int) (map[uuid.UUID]MonitorCounts, error) {
	out := MonitorPage{Cards: map[uuid.UUID]MonitorCounts{}}
	err := s.countPage(ctx, MonitorFilter{Schedules: schedules, Session: MonitorOpenSession, BlurLimit: blurLimit}, &out)
	return out.Cards, err
}

const monitorReachSQL = monitorMembersSQL + `
SELECT COALESCE(schedule_id::text, 'all'), count(DISTINCT student_id)::int,
       count(DISTINCT student_id) FILTER (WHERE @students::uuid[] IS NULL OR student_id = ANY(@students::uuid[]))::int
FROM members GROUP BY GROUPING SETS ((schedule_id), ())`

const monitorRoomsSQL = monitorMembersSQL + `
SELECT DISTINCT r.name FROM event_rooms r WHERE r.id IN (
    SELECT room_id FROM exam_schedules WHERE id = ANY(@schedules::uuid[])
    UNION ALL
    SELECT room_id FROM exam_attempts WHERE schedule_id = ANY(@schedules::uuid[])
    UNION ALL
    SELECT rm.room_id FROM members m
    JOIN exam_schedules sch ON sch.id = m.schedule_id
    JOIN event_room_members rm ON rm.student_id = m.student_id
    JOIN event_rooms er ON er.id = rm.room_id AND er.event_id = sch.event_id
) ORDER BY r.name`

const monitorSessionsSQL = monitorMembersSQL + `
SELECT name FROM exam_sessions WHERE id IN (
    SELECT COALESCE(a.session_id, s.session_id) FROM members m
    JOIN students s ON s.id = m.student_id
    LEFT JOIN exam_attempts a ON a.schedule_id = m.schedule_id AND a.student_id = m.student_id
) ORDER BY name`

// Options membaca pilihan saringan Monitor untuk beberapa jadwal.
func (s *MonitorService) Options(ctx context.Context, schedules, students []uuid.UUID) (MonitorOptions, error) {
	out := MonitorOptions{Rooms: []string{}, Sessions: []string{}, Reach: map[string]int{}}
	if len(schedules) == 0 {
		return out, nil
	}
	args := pgx.NamedArgs{"schedules": schedules, "students": students}
	rows, err := s.pool.Query(ctx, monitorReachSQL, args)
	if err != nil {
		return out, err
	}
	var key string
	var reach, kept int
	if _, err := pgx.ForEachRow(rows, []any{&key, &reach, &kept}, func() error {
		out.Reach[key] = reach
		if key == "all" {
			out.Students = kept
		}
		return nil
	}); err != nil {
		return out, err
	}
	if out.Rooms, err = s.names(ctx, monitorRoomsSQL, args); err != nil {
		return out, err
	}
	out.Sessions, err = s.names(ctx, monitorSessionsSQL, args)
	return out, err
}

func (s *MonitorService) names(ctx context.Context, sql string, args pgx.NamedArgs) ([]string, error) {
	rows, err := s.pool.Query(ctx, sql, args)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StudentIDs mengembalikan peserta beberapa jadwal, masing-masing sekali.
func (s *MonitorService) StudentIDs(ctx context.Context, schedules, students []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, monitorMembersSQL+`
SELECT DISTINCT student_id FROM members WHERE @students::uuid[] IS NULL OR student_id = ANY(@students::uuid[])`,
		pgx.NamedArgs{"schedules": schedules, "students": students})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
