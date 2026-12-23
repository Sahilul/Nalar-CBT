package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
)

// ErrEventLocked dikembalikan bila jadwal tidak boleh diubah.
var ErrEventLocked = errors.New("jadwal terkunci")

// Event adalah satu kegiatan ujian.
type Event struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	StartsOn      *time.Time `json:"starts_on,omitempty"`
	EndsOn        *time.Time `json:"ends_on,omitempty"`
	IsActive      bool       `json:"is_active"`
	RoomCount     int64      `json:"room_count"`
	ScheduleCount int64      `json:"schedule_count"`
}

// EventInput adalah masukan pembuatan/perubahan event.
type EventInput struct {
	Code        string
	Name        string
	Description string
	StartsOn    string
	EndsOn      string
	IsActive    bool
}

// Room adalah ruang ujian.
type Room struct {
	ID          uuid.UUID `json:"id"`
	EventID     uuid.UUID `json:"event_id"`
	Name        string    `json:"name"`
	Capacity    int32     `json:"capacity"`
	Location    string    `json:"location"`
	MemberCount int64     `json:"member_count"`
}

// RoomMember adalah peserta dalam ruang.
type RoomMember struct {
	StudentID   uuid.UUID `json:"student_id"`
	ExamNo      string    `json:"exam_no"`
	StudentName string    `json:"student_name"`
	MajorName   string    `json:"major_name"`
	SeatNo      int32     `json:"seat_no"`
}

// Schedule adalah jadwal ujian.
type Schedule struct {
	ID        uuid.UUID `json:"id"`
	EventID   uuid.UUID `json:"event_id"`
	EventName string    `json:"event_name"`
	// OpenSessionID adalah sesi yang sedang dibuka; nil berarti Tertutup.
	OpenSessionID    *uuid.UUID `json:"open_session_id,omitempty"`
	SessionName      string     `json:"session_name"`
	ExamDate         *time.Time `json:"exam_date,omitempty"`
	RoomID           *uuid.UUID `json:"room_id,omitempty"`
	RoomName         string     `json:"room_name"`
	Name             string     `json:"name"`
	DurationMin      int32      `json:"duration_min"`
	MinSubmitMin     int32      `json:"min_submit_min"`
	ShuffleQuestions bool       `json:"shuffle_questions"`
	ShuffleOptions   bool       `json:"shuffle_options"`
	ShowResult       bool       `json:"show_result"`
	StartTime        string     `json:"start_time"` // JJ:MM
	GroupName        string     `json:"group_name"` // nama group target, dipisah koma
	IsActive         bool       `json:"is_active"`
	PartCount        int64      `json:"part_count"`
	BankCode         string     `json:"bank_code"` // diisi ListSchedules
	TransitionSec    int32      `json:"transition_sec"`
	AllowVoid        bool       `json:"allow_void"`
	UseToken         bool       `json:"use_token"`
	// Ulang otomatis bila nilai di bawah KKM (docs/spec/ulang-otomatis.md).
	RetakeEnabled bool    `json:"retake_enabled"`
	KKM           float64 `json:"kkm"`
	MaxRetakes    int32   `json:"max_retakes"` // 0 = tanpa batas
	// AIGrading: jawaban Uraian dan Setuju/Tidak dinilai Koreksi AI
	// (docs/spec/koreksi-ai.md).
	AIGrading bool `json:"ai_grading"`

	// Rentang tanggal event, untuk cek kesiapan (diisi GetSchedule).
	eventStartsOn, eventEndsOn *time.Time
}

// SchedulePart adalah bank soal dalam jadwal.
type SchedulePart struct {
	BankID        uuid.UUID `json:"bank_id"`
	BankCode      string    `json:"bank_code"`
	BankName      string    `json:"bank_name"`
	Position      int32     `json:"position"`
	Weight        float64   `json:"weight"`
	IsLocked      bool      `json:"is_locked"`
	QuestionCount int64     `json:"question_count"`
}

// ScheduleInput adalah masukan pembuatan/perubahan jadwal.
type ScheduleInput struct {
	EventID          string
	ExamDate         string // YYYY-MM-DD
	StartTime        string // JJ:MM
	RoomID           string
	Name             string
	DurationMin      int32
	MinSubmitMin     int32
	ShuffleQuestions bool
	ShuffleOptions   bool
	ShowResult       bool
	TransitionSec    int32
	AllowVoid        bool
	UseToken         bool
	// Ulang otomatis: KKM 0-100 wajib bila aktif; MaxRetakes 0 = tanpa batas.
	RetakeEnabled bool
	KKM           string // isian form; boleh desimal dengan titik atau koma
	MaxRetakes    int32
	// AIGrading: jawaban Uraian dan Setuju/Tidak dinilai Koreksi AI.
	AIGrading bool
	// BankID adalah bank soal jadwal. Satu jadwal memakai satu bank soal.
	BankID string
	// GroupIDs adalah group target; pesertanya adalah anggota semua group ini.
	GroupIDs []string
}

// Readiness adalah hasil cek kesiapan jadwal.
type Readiness struct {
	OK       bool     `json:"ok"`
	Problems []string `json:"problems"`
}

// EventService mengelola event, ruang, sesi, dan jadwal.
type EventService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
	ai   *AIService
}

// SetAI memasang Koreksi AI untuk pemeriksaan ulang otomatis.
func (s *EventService) SetAI(ai *AIService) { s.ai = ai }

// NewEventService membuat EventService.
func NewEventService(pool *pgxpool.Pool) *EventService {
	return &EventService{q: gen.New(pool), pool: pool}
}

// ListEvents mengembalikan daftar event.
func (s *EventService) ListEvents(ctx context.Context, q string) ([]Event, error) {
	rows, err := s.q.ListEvents(ctx, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, Event{
			ID:            r.ID,
			Code:          r.Code,
			Name:          r.Name,
			Description:   r.Description,
			StartsOn:      datePtr(r.StartsOn),
			EndsOn:        datePtr(r.EndsOn),
			IsActive:      r.IsActive,
			RoomCount:     r.RoomCount,
			ScheduleCount: r.ScheduleCount,
		})
	}
	return out, nil
}

// GetEvent mengambil satu event.
func (s *EventService) GetEvent(ctx context.Context, id uuid.UUID) (*Event, error) {
	r, err := s.q.GetEvent(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &Event{
		ID:            r.ID,
		Code:          r.Code,
		Name:          r.Name,
		Description:   r.Description,
		StartsOn:      datePtr(r.StartsOn),
		EndsOn:        datePtr(r.EndsOn),
		IsActive:      r.IsActive,
		RoomCount:     r.RoomCount,
		ScheduleCount: r.ScheduleCount,
	}, nil
}

// CreateEvent membuat event baru.
func (s *EventService) CreateEvent(ctx context.Context, in EventInput) (uuid.UUID, error) {
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		return uuid.Nil, fmt.Errorf("%w: kode dan nama event wajib diisi", ErrValidation)
	}
	starts, err := optionalDate(in.StartsOn)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: tanggal mulai tidak valid", ErrValidation)
	}
	ends, err := optionalDate(in.EndsOn)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: tanggal selesai tidak valid", ErrValidation)
	}
	if err := eventDateOrder(starts, ends); err != nil {
		return uuid.Nil, err
	}
	r, err := s.q.CreateEvent(ctx, gen.CreateEventParams{
		Code:        strings.TrimSpace(in.Code),
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		StartsOn:    starts,
		EndsOn:      ends,
		IsActive:    in.IsActive,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return r.ID, nil
}

// UpdateEvent mengubah event.
func (s *EventService) UpdateEvent(ctx context.Context, id uuid.UUID, in EventInput) error {
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: kode dan nama event wajib diisi", ErrValidation)
	}
	starts, err := optionalDate(in.StartsOn)
	if err != nil {
		return fmt.Errorf("%w: tanggal mulai tidak valid", ErrValidation)
	}
	ends, err := optionalDate(in.EndsOn)
	if err != nil {
		return fmt.Errorf("%w: tanggal selesai tidak valid", ErrValidation)
	}
	if err := eventDateOrder(starts, ends); err != nil {
		return err
	}
	return s.q.UpdateEvent(ctx, gen.UpdateEventParams{
		ID:          id,
		Code:        strings.TrimSpace(in.Code),
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		StartsOn:    starts,
		EndsOn:      ends,
		IsActive:    in.IsActive,
	})
}

// eventDateOrder menolak tanggal selesai sebelum tanggal mulai; kalau
// diterima, semua tanggal jadwal kemudian ditolak "di luar rentang".
func eventDateOrder(starts, ends pgtype.Date) error {
	if starts.Valid && ends.Valid && ends.Time.Before(starts.Time) {
		return fmt.Errorf("%w: tanggal selesai tidak boleh sebelum tanggal mulai", ErrValidation)
	}
	return nil
}

// DeleteEvents menghapus event beserta isinya. Ditolak bila ada jadwalnya
// yang sudah dikerjakan peserta (sama dengan hapus jadwal): hasil ujian dan
// koreksi esai ikut terhapus bila event dihapus.
func (s *EventService) DeleteEvents(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.withTx(ctx, func(q *gen.Queries) error {
		if err := lockSchedules(ctx, q, nil, ids); err != nil {
			return err
		}
		busy, err := q.ListEventSchedulesWithWork(ctx, ids)
		if err != nil {
			return err
		}
		if len(busy) > 0 {
			return fmt.Errorf("%w: event punya jadwal yang sudah dikerjakan peserta sehingga tidak dapat dihapus: %s", ErrValidation, strings.Join(busy, ", "))
		}
		_, err = q.DeleteIdleEvents(ctx, ids)
		return err
	})
}

// lockSchedules mengunci jadwal (menurut id atau event) dan attempt-nya
// sampai transaksi selesai, supaya cek "sudah dikerjakan" tetap benar
// sampai perubahan disimpan.
func lockSchedules(ctx context.Context, q *gen.Queries, ids, eventIDs []uuid.UUID) error {
	if err := q.LockSchedulesForChange(ctx, gen.LockSchedulesForChangeParams{Ids: ids, EventIds: eventIDs}); err != nil {
		return err
	}
	return q.LockScheduleAttemptsForChange(ctx, gen.LockScheduleAttemptsForChangeParams{Ids: ids, EventIds: eventIDs})
}

// ListRooms mengembalikan ruang milik event.
func (s *EventService) ListRooms(ctx context.Context, eventID uuid.UUID) ([]Room, error) {
	rows, err := s.q.ListEventRooms(ctx, eventID)
	if err != nil {
		return nil, err
	}
	out := make([]Room, 0, len(rows))
	for _, r := range rows {
		out = append(out, Room{
			ID:          r.ID,
			EventID:     r.EventID,
			Name:        r.Name,
			Capacity:    r.Capacity,
			Location:    r.Location,
			MemberCount: r.MemberCount,
		})
	}
	return out, nil
}

// GetRoom mengambil satu ruang.
func (s *EventService) GetRoom(ctx context.Context, id uuid.UUID) (Room, error) {
	r, err := s.q.GetEventRoom(ctx, id)
	if err != nil {
		return Room{}, err
	}
	return Room{
		ID:          r.ID,
		EventID:     r.EventID,
		Name:        r.Name,
		Capacity:    r.Capacity,
		Location:    r.Location,
		MemberCount: r.MemberCount,
	}, nil
}

// CreateRoom membuat ruang baru.
func (s *EventService) CreateRoom(ctx context.Context, eventID uuid.UUID, name string, capacity int32, location string) (uuid.UUID, error) {
	if strings.TrimSpace(name) == "" {
		return uuid.Nil, fmt.Errorf("%w: nama ruang wajib diisi", ErrValidation)
	}
	r, err := s.q.CreateEventRoom(ctx, gen.CreateEventRoomParams{
		EventID:  eventID,
		Name:     strings.TrimSpace(name),
		Capacity: capacity,
		Location: strings.TrimSpace(location),
	})
	if err != nil {
		return uuid.Nil, err
	}
	return r.ID, nil
}

// UpdateRoom mengubah ruang.
func (s *EventService) UpdateRoom(ctx context.Context, id uuid.UUID, name string, capacity int32, location string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: nama ruang wajib diisi", ErrValidation)
	}
	return s.q.UpdateEventRoom(ctx, gen.UpdateEventRoomParams{
		ID:       id,
		Name:     strings.TrimSpace(name),
		Capacity: capacity,
		Location: strings.TrimSpace(location),
	})
}

// DeleteRooms menghapus ruang.
func (s *EventService) DeleteRooms(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteEventRooms(ctx, ids)
}

// ListRoomMembers mengembalikan anggota ruang.
func (s *EventService) ListRoomMembers(ctx context.Context, roomID uuid.UUID) ([]RoomMember, error) {
	rows, err := s.q.ListRoomMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	out := make([]RoomMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, RoomMember{
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName.String,
			SeatNo:      r.SeatNo,
		})
	}
	return out, nil
}

// Participant adalah peserta event beserta ruang dan sesi.
type Participant struct {
	StudentID   uuid.UUID
	ExamNo      string
	StudentName string
	MajorName   string
	RoomID      uuid.UUID
	RoomName    string
	SessionName string
	SeatNo      int32
	PhotoPath   string
	Password    string // kosong bila hanya tersimpan sebagai hash
}

// ListParticipants mengambil peserta event, opsional difilter per ruang dan
// per sesi (uuid.Nil = semua).
func (s *EventService) ListParticipants(ctx context.Context, eventID, roomID, sessionID uuid.UUID) ([]Participant, error) {
	rows, err := s.q.ListEventParticipants(ctx, gen.ListEventParticipantsParams{
		EventID:   eventID,
		RoomID:    roomID,
		SessionID: sessionID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Participant, 0, len(rows))
	for _, r := range rows {
		out = append(out, Participant{
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName,
			RoomID:      r.RoomID,
			RoomName:    r.RoomName,
			SessionName: r.SessionName,
			SeatNo:      r.SeatNo,
			PhotoPath:   r.PhotoPath,
			Password:    r.Password,
		})
	}
	return out, nil
}

// CountStudentsWithoutRoom menghitung peserta jadwal event yang belum
// ditempatkan di ruang mana pun pada event itu.
func (s *EventService) CountStudentsWithoutRoom(ctx context.Context, eventID uuid.UUID) (int64, error) {
	return s.q.CountEventStudentsWithoutRoom(ctx, eventID)
}

// RoomAddResult merangkum penempatan peserta ke satu ruang.
type RoomAddResult struct {
	Added   int      // baru masuk ruang ini, termasuk yang pindah
	Moved   int      // dipindah dari ruang lain pada event yang sama
	Missing []string // nomor ujian yang tidak ditemukan
}

// AddRoomMembersByExamNo menempatkan peserta di ruang berdasarkan nomor
// ujian. Peserta yang sudah di ruang lain pada event yang sama dipindah.
func (s *EventService) AddRoomMembersByExamNo(ctx context.Context, roomID uuid.UUID, examNos []string) (RoomAddResult, error) {
	var res RoomAddResult
	clean := make([]string, 0, len(examNos))
	seen := map[string]bool{}
	for _, n := range examNos {
		n = NormalizeExamNo(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, n)
	}
	if len(clean) == 0 {
		return res, nil
	}
	rows, err := s.q.ListStudentIDsByExamNo(ctx, clean)
	if err != nil {
		return res, err
	}
	found := map[string]bool{}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		found[NormalizeExamNo(r.ExamNo)] = true
		ids = append(ids, r.ID)
	}
	for _, n := range clean {
		if !found[n] {
			res.Missing = append(res.Missing, n)
		}
	}
	if len(ids) == 0 {
		return res, nil
	}
	added, err := s.AddRoomMembers(ctx, roomID, ids)
	res.Added, res.Moved = added.Added, added.Moved
	return res, err
}

// AddRoomMembers menempatkan peserta di ruang. Peserta yang sudah di ruang
// lain pada event yang sama dipindah.
func (s *EventService) AddRoomMembers(ctx context.Context, roomID uuid.UUID, ids []uuid.UUID) (RoomAddResult, error) {
	var res RoomAddResult
	err := s.withTx(ctx, func(q *gen.Queries) error {
		if err := q.LockRoomsOfSameEvent(ctx, roomID); err != nil {
			return err
		}
		moved, err := q.RemoveFromOtherRooms(ctx, gen.RemoveFromOtherRoomsParams{RoomID: roomID, StudentIds: ids})
		if err != nil {
			return err
		}
		added, err := q.AddRoomMembers(ctx, gen.AddRoomMembersParams{RoomID: roomID, Column2: ids})
		res.Added, res.Moved = int(added), int(moved)
		return err
	})
	return res, err
}

// RoomsOfStudents memeriksa penempatan peserta pada event pemilik roomID: here
// berisi yang sudah di ruang itu, from nama ruang lain yang ditempati.
func (s *EventService) RoomsOfStudents(ctx context.Context, roomID uuid.UUID, ids []uuid.UUID) (here map[uuid.UUID]bool, from map[uuid.UUID]string, err error) {
	here, from = map[uuid.UUID]bool{}, map[uuid.UUID]string{}
	rows, err := s.pool.Query(ctx, `
		SELECT m.student_id, r.id, r.name
		FROM event_rooms t
		JOIN event_rooms r ON r.event_id = t.event_id
		JOIN event_room_members m ON m.room_id = r.id
		WHERE t.id = $1 AND m.student_id = ANY($2)`, roomID, ids)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var student, room uuid.UUID
		var name string
		if err := rows.Scan(&student, &room, &name); err != nil {
			return nil, nil, err
		}
		if room == roomID {
			here[student] = true
		} else {
			from[student] = name
		}
	}
	return here, from, rows.Err()
}

// RemoveRoomMembers mengeluarkan peserta dari ruang.
func (s *EventService) RemoveRoomMembers(ctx context.Context, roomID uuid.UUID, studentIDs []uuid.UUID) error {
	if len(studentIDs) == 0 {
		return nil
	}
	return s.q.RemoveRoomMembers(ctx, gen.RemoveRoomMembersParams{
		RoomID:  roomID,
		Column2: studentIDs,
	})
}

// ListSchedules mengembalikan jadwal, opsional per event.
func (s *EventService) ListSchedules(ctx context.Context, eventID string) ([]Schedule, error) {
	eid, err := optionalUUID(eventID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListExamSchedules(ctx, eid)
	if err != nil {
		return nil, err
	}
	out := make([]Schedule, 0, len(rows))
	for _, r := range rows {
		sc := scheduleFromRow(
			r.ID, r.EventID, r.OpenSessionID, r.RoomID, r.Name, r.DurationMin, r.MinSubmitMin,
			r.ShuffleQuestions, r.ShuffleOptions, r.ShowResult,
			r.IsActive, r.EventName, r.SessionName, r.RoomName, r.GroupName, r.PartCount,
		)
		sc.StartTime, sc.BankCode = clockText(r.StartTime), r.BankCode
		sc.TransitionSec, sc.AllowVoid, sc.UseToken = r.TransitionSec, r.AllowVoid, r.UseToken
		sc.RetakeEnabled, sc.KKM, sc.MaxRetakes = r.RetakeEnabled, numericFloat(r.Kkm), r.MaxRetakes
		sc.AIGrading = r.AiGrading
		sc.ExamDate = datePtr(r.ExamDate)
		out = append(out, sc)
	}
	return out, nil
}

// GetSchedule mengambil satu jadwal.
func (s *EventService) GetSchedule(ctx context.Context, id uuid.UUID) (*Schedule, error) {
	r, err := s.q.GetExamSchedule(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	sc := scheduleFromRow(
		r.ID, r.EventID, r.OpenSessionID, r.RoomID, r.Name, r.DurationMin, r.MinSubmitMin,
		r.ShuffleQuestions, r.ShuffleOptions, r.ShowResult,
		r.IsActive, r.EventName, r.SessionName, r.RoomName, r.GroupName, r.PartCount,
	)
	sc.StartTime = clockText(r.StartTime)
	sc.TransitionSec, sc.AllowVoid, sc.UseToken = r.TransitionSec, r.AllowVoid, r.UseToken
	sc.RetakeEnabled, sc.KKM, sc.MaxRetakes = r.RetakeEnabled, numericFloat(r.Kkm), r.MaxRetakes
	sc.AIGrading = r.AiGrading
	sc.ExamDate = datePtr(r.ExamDate)
	sc.eventStartsOn, sc.eventEndsOn = datePtr(r.EventStartsOn), datePtr(r.EventEndsOn)
	return &sc, nil
}

// scheduleExamDate memeriksa tanggal ujian: wajib dan di dalam rentang event.
func (s *EventService) scheduleExamDate(ctx context.Context, eventID uuid.UUID, raw string) (pgtype.Date, error) {
	d, err := optionalDate(raw)
	if err != nil {
		return d, fmt.Errorf("%w: tanggal ujian tidak valid", ErrValidation)
	}
	if !d.Valid {
		return d, fmt.Errorf("%w: tanggal ujian wajib diisi", ErrValidation)
	}
	ev, err := s.q.GetEvent(ctx, eventID)
	if err != nil {
		return d, fmt.Errorf("%w: event tidak ditemukan", ErrValidation)
	}
	if msg := dateOutsideEvent(d.Time, datePtr(ev.StartsOn), datePtr(ev.EndsOn)); msg != "" {
		return d, fmt.Errorf("%w: %s", ErrValidation, msg)
	}
	return d, nil
}

// scheduleRoom memeriksa ruang jadwal (kosong = semua ruang) milik event jadwal.
func (s *EventService) scheduleRoom(ctx context.Context, eventID uuid.UUID, raw string) (uuid.UUID, error) {
	id, err := optionalUUID(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: ruang tidak valid", ErrValidation)
	}
	if id == uuid.Nil {
		return id, nil
	}
	room, err := s.q.GetEventRoom(ctx, id)
	if err != nil || room.EventID != eventID {
		return uuid.Nil, fmt.Errorf("%w: ruang bukan milik event jadwal", ErrValidation)
	}
	return id, nil
}

// dateOutsideEvent menjelaskan bila tanggal ujian di luar rentang event.
func dateOutsideEvent(d time.Time, start, end *time.Time) string {
	if start != nil && d.Before(*start) || end != nil && d.After(*end) {
		return "tanggal ujian " + d.Format("02-01-2006") + " di luar rentang tanggal event"
	}
	return ""
}

// CreateSchedule membuat jadwal baru beserta part dan target peserta.
func (s *EventService) CreateSchedule(ctx context.Context, in ScheduleInput) (uuid.UUID, error) {
	eventID, err := uuid.Parse(in.EventID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: event tidak valid", ErrValidation)
	}
	if strings.TrimSpace(in.Name) == "" {
		return uuid.Nil, fmt.Errorf("%w: nama jadwal wajib diisi", ErrValidation)
	}
	if in.DurationMin <= 0 {
		return uuid.Nil, fmt.Errorf("%w: durasi harus lebih dari 0", ErrValidation)
	}
	examDate, err := s.scheduleExamDate(ctx, eventID, in.ExamDate)
	if err != nil {
		return uuid.Nil, err
	}
	roomID, err := s.scheduleRoom(ctx, eventID, in.RoomID)
	if err != nil {
		return uuid.Nil, err
	}
	start, bankID, groupIDs, err := scheduleTargets(in)
	if err != nil {
		return uuid.Nil, err
	}
	retake, err := s.scheduleRetake(ctx, in, []uuid.UUID{bankID})
	if err != nil {
		return uuid.Nil, err
	}
	var newID uuid.UUID
	err = s.withTx(ctx, func(q *gen.Queries) error {
		r, err := q.CreateExamSchedule(ctx, gen.CreateExamScheduleParams{
			EventID:          eventID,
			ExamDate:         examDate,
			RoomID:           pgUUID(roomID),
			Name:             strings.TrimSpace(in.Name),
			DurationMin:      in.DurationMin,
			MinSubmitMin:     in.MinSubmitMin,
			ShuffleQuestions: in.ShuffleQuestions,
			ShuffleOptions:   in.ShuffleOptions,
			ShowResult:       in.ShowResult,
			StartTime:        start,
			TransitionSec:    max(in.TransitionSec, 0),
			AllowVoid:        in.AllowVoid,
			UseToken:         in.UseToken,
			RetakeEnabled:    retake.enabled,
			Kkm:              retake.kkm,
			MaxRetakes:       retake.max,
			AiGrading:        in.AIGrading,
		})
		if err != nil {
			return err
		}
		newID = r
		return replaceTargets(ctx, q, newID, bankID, groupIDs)
	})
	if err != nil {
		return uuid.Nil, err
	}
	return newID, nil
}

// UpdateSchedule mengubah jadwal beserta part dan target peserta.
func (s *EventService) UpdateSchedule(ctx context.Context, id uuid.UUID, in ScheduleInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama jadwal wajib diisi", ErrValidation)
	}
	if in.DurationMin <= 0 {
		return fmt.Errorf("%w: durasi harus lebih dari 0", ErrValidation)
	}
	cur, err := s.GetSchedule(ctx, id)
	if err != nil {
		return err
	}
	examDate, err := s.scheduleExamDate(ctx, cur.EventID, in.ExamDate)
	if err != nil {
		return err
	}
	roomID, err := s.scheduleRoom(ctx, cur.EventID, in.RoomID)
	if err != nil {
		return err
	}
	start, bankID, groupIDs, err := scheduleTargets(in)
	if err != nil {
		return err
	}
	parts, err := s.ListParts(ctx, id)
	if err != nil {
		return err
	}
	// Bank sama dengan bank pertama: part lama (termasuk bank ke-2 dst. pada
	// jadwal lama) dipertahankan. Bank lain: semua part diganti satu bank.
	bankChanged := len(parts) == 0 || parts[0].BankID != bankID
	banks := []uuid.UUID{bankID}
	if !bankChanged {
		banks = banks[:0]
		for _, p := range parts {
			banks = append(banks, p.BankID)
		}
	}
	retake, err := s.scheduleRetake(ctx, in, banks)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(q *gen.Queries) error {
		if bankChanged && len(parts) > 0 {
			if err := lockSchedules(ctx, q, []uuid.UUID{id}, nil); err != nil {
				return err
			}
			busy, err := q.ListSchedulesWithWork(ctx, []uuid.UUID{id})
			if err != nil {
				return err
			}
			if len(busy) > 0 {
				return fmt.Errorf("%w: bank soal tidak bisa diganti karena jadwal sudah dikerjakan peserta. Buat jadwal baru untuk bank soal lain", ErrValidation)
			}
		}
		if err := q.UpdateExamSchedule(ctx, gen.UpdateExamScheduleParams{
			ID:               id,
			ExamDate:         examDate,
			RoomID:           pgUUID(roomID),
			Name:             strings.TrimSpace(in.Name),
			DurationMin:      in.DurationMin,
			MinSubmitMin:     in.MinSubmitMin,
			ShuffleQuestions: in.ShuffleQuestions,
			ShuffleOptions:   in.ShuffleOptions,
			ShowResult:       in.ShowResult,
			StartTime:        start,
			TransitionSec:    max(in.TransitionSec, 0),
			AllowVoid:        in.AllowVoid,
			UseToken:         in.UseToken,
			RetakeEnabled:    retake.enabled,
			Kkm:              retake.kkm,
			MaxRetakes:       retake.max,
			AiGrading:        in.AIGrading,
		}); err != nil {
			return err
		}
		if bankChanged {
			if err := replaceParts(ctx, q, id, bankID); err != nil {
				return err
			}
		}
		return replaceGroups(ctx, q, id, groupIDs)
	})
}

// DeleteSchedules menghapus jadwal. Bila satu saja sudah dikerjakan peserta,
// tidak ada yang dihapus. Cek dan hapus berjalan dalam satu transaksi dengan
// jadwal terkunci, jadi peserta yang menekan Mulai di sela-selanya tidak
// kehilangan attempt-nya.
func (s *EventService) DeleteSchedules(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.withTx(ctx, func(q *gen.Queries) error {
		if err := lockSchedules(ctx, q, ids, nil); err != nil {
			return err
		}
		busy, err := q.ListSchedulesWithWork(ctx, ids)
		if err != nil {
			return err
		}
		if len(busy) > 0 {
			return fmt.Errorf("%w: jadwal sudah dikerjakan peserta sehingga tidak dapat dihapus: %s", ErrValidation, strings.Join(busy, ", "))
		}
		_, err = q.DeleteIdleSchedules(ctx, ids)
		return err
	})
}

// TransferSchedules memindahkan jadwal ke event lain. Ruang dikosongkan
// karena ruang terikat pada event asal.
func (s *EventService) TransferSchedules(ctx context.Context, ids []uuid.UUID, eventID uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if _, err := s.q.GetEvent(ctx, eventID); err != nil {
		return 0, fmt.Errorf("%w: event tujuan tidak ditemukan", ErrValidation)
	}
	return s.q.TransferExamSchedules(ctx, gen.TransferExamSchedulesParams{Column1: ids, EventID: eventID})
}

// DuplicateSchedule menyalin jadwal beserta part dan target peserta.
func (s *EventService) DuplicateSchedule(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	src, err := s.GetSchedule(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	parts, err := s.ListParts(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	groups, err := s.ListScheduleGroups(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	in := ScheduleInput{
		EventID:          src.EventID.String(),
		StartTime:        src.StartTime,
		Name:             src.Name + " (salinan)",
		DurationMin:      src.DurationMin,
		MinSubmitMin:     src.MinSubmitMin,
		ShuffleQuestions: src.ShuffleQuestions,
		ShuffleOptions:   src.ShuffleOptions,
		ShowResult:       src.ShowResult,
		TransitionSec:    src.TransitionSec,
		AllowVoid:        src.AllowVoid,
		UseToken:         src.UseToken,
		RetakeEnabled:    src.RetakeEnabled,
		MaxRetakes:       src.MaxRetakes,
		AIGrading:        src.AIGrading,
	}
	if src.RetakeEnabled {
		in.KKM = strconv.FormatFloat(src.KKM, 'f', -1, 64)
	}
	if src.ExamDate != nil {
		in.ExamDate = src.ExamDate.Format("2006-01-02")
	}
	if src.RoomID != nil {
		in.RoomID = src.RoomID.String()
	}
	// Jadwal lama bisa punya beberapa bank; salinannya memakai bank pertama.
	if len(parts) > 0 {
		in.BankID = parts[0].BankID.String()
	}
	for _, g := range groups {
		in.GroupIDs = append(in.GroupIDs, g.ID.String())
	}
	return s.CreateSchedule(ctx, in)
}

// scheduleRetakeValues adalah isian ulang otomatis yang sudah diperiksa.
type scheduleRetakeValues struct {
	enabled bool
	kkm     pgtype.Numeric
	max     int32
}

// scheduleRetake memeriksa isian ulang otomatis. KKM wajib 0-100 bila
// aktif. Bank jadwal tidak boleh berisi soal yang dikoreksi manual karena
// nilainya baru ada setelah dikoreksi, kecuali jadwal memakai Koreksi AI dan
// AI bisa menilai semua soal itu (keputusan B diubah oleh koreksi-ai.md).
func (s *EventService) scheduleRetake(ctx context.Context, in ScheduleInput, banks []uuid.UUID) (scheduleRetakeValues, error) {
	out := scheduleRetakeValues{enabled: in.RetakeEnabled, max: max(in.MaxRetakes, 0)}
	raw := strings.ReplaceAll(strings.TrimSpace(in.KKM), ",", ".")
	if raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 || v > 100 || math.IsNaN(v) {
			return out, fmt.Errorf("%w: KKM harus angka 0 sampai 100", ErrValidation)
		}
		out.kkm = numericFromFloat(math.Round(v*100) / 100)
	}
	if !in.RetakeEnabled {
		return out, nil
	}
	if raw == "" {
		return out, fmt.Errorf("%w: KKM wajib diisi bila ulang otomatis aktif", ErrValidation)
	}
	if in.MaxRetakes < 0 {
		return out, fmt.Errorf("%w: maksimal mengulang tidak boleh negatif", ErrValidation)
	}
	n, err := s.q.CountBankQuestionsOfTypes(ctx, gen.CountBankQuestionsOfTypesParams{BankIds: banks, Types: essayTypes})
	if err != nil {
		return out, err
	}
	if n > 0 {
		if err := s.aiCoversManual(ctx, in, banks); err != nil {
			return out, err
		}
	}
	return out, nil
}

// aiCoversManual memeriksa bahwa Koreksi AI bisa menilai semua soal manual
// jadwal: Koreksi AI aktif untuk jadwal, setiap soal punya jawaban rujukan
// atau pedoman, dan soal bergambar hanya bila model bisa membaca gambar.
func (s *EventService) aiCoversManual(ctx context.Context, in ScheduleInput, banks []uuid.UUID) error {
	enabled, vision := false, false
	if s.ai != nil {
		st, err := s.ai.Settings(ctx)
		if err != nil {
			return err
		}
		enabled, vision = st.Enabled, st.Vision
	}
	if !in.AIGrading || !enabled {
		return fmt.Errorf("%w: ulang otomatis untuk jadwal berisi soal Uraian atau Setuju/Tidak hanya bisa bila jadwal memakai Koreksi AI, karena nilainya baru ada setelah dikoreksi", ErrValidation)
	}
	r, err := s.q.CountManualQuestionsWithoutGuide(ctx, gen.CountManualQuestionsWithoutGuideParams{BankIds: banks, Types: essayTypes})
	if err != nil {
		return err
	}
	if r.WithoutGuide > 0 {
		return fmt.Errorf("%w: %d soal Uraian atau Setuju/Tidak belum punya jawaban rujukan atau pedoman penilaian, jadi tetap dikoreksi guru. Lengkapi dulu di bank soal, atau matikan ulang otomatis", ErrValidation, r.WithoutGuide)
	}
	if r.WithImage > 0 && !vision {
		return fmt.Errorf("%w: %d soal Uraian atau Setuju/Tidak bergambar, sedangkan model Koreksi AI diatur tidak membaca gambar", ErrValidation, r.WithImage)
	}
	return nil
}

// ListParts mengembalikan part bank soal pada jadwal.
func (s *EventService) ListParts(ctx context.Context, scheduleID uuid.UUID) ([]SchedulePart, error) {
	rows, err := s.q.ListScheduleParts(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]SchedulePart, 0, len(rows))
	for _, r := range rows {
		out = append(out, SchedulePart{
			BankID:        r.BankID,
			BankCode:      r.BankCode,
			BankName:      r.BankName,
			Position:      r.Position,
			Weight:        numericFloat(r.Weight),
			IsLocked:      r.IsLocked,
			QuestionCount: r.QuestionCount,
		})
	}
	return out, nil
}

// ScheduleGroup adalah satu group target jadwal.
type ScheduleGroup struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ListScheduleGroups mengembalikan group target jadwal.
func (s *EventService) ListScheduleGroups(ctx context.Context, scheduleID uuid.UUID) ([]ScheduleGroup, error) {
	rows, err := s.q.ListScheduleGroups(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleGroup, 0, len(rows))
	for _, r := range rows {
		out = append(out, ScheduleGroup{ID: r.GroupID, Name: r.Name})
	}
	return out, nil
}

// CheckReadiness memeriksa kesiapan jadwal sebelum ujian.
func (s *EventService) CheckReadiness(ctx context.Context, id uuid.UUID) (Readiness, error) {
	sc, err := s.GetSchedule(ctx, id)
	if err != nil {
		return Readiness{}, err
	}
	parts, err := s.ListParts(ctx, id)
	if err != nil {
		return Readiness{}, err
	}
	groups, err := s.ListScheduleGroups(ctx, id)
	if err != nil {
		return Readiness{}, err
	}
	r := Readiness{OK: true}
	if len(parts) == 0 {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memiliki bank soal")
	}
	// Kunci bank soal bukan syarat ujian: kunci menjaga kerahasiaan soal dari
	// selain pembuatnya, bukan menandai soal sudah final.
	for _, p := range parts {
		if p.QuestionCount == 0 {
			r.OK = false
			r.Problems = append(r.Problems, fmt.Sprintf("Bank soal %s belum memiliki soal", p.BankCode))
		}
	}
	for _, p := range parts {
		nums, err := s.incompleteQuestions(ctx, p.BankID)
		if err != nil {
			return Readiness{}, err
		}
		if len(nums) > 0 {
			r.OK = false
			r.Problems = append(r.Problems, fmt.Sprintf("Bank soal %s punya soal belum lengkap (nomor %s): audio Listening belum diunggah atau posisi titik label belum diatur", p.BankCode, strings.Join(nums, ", ")))
		}
	}
	if len(groups) == 0 {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memiliki target group")
	}
	if sc.ExamDate == nil {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memiliki tanggal ujian")
	} else if msg := dateOutsideEvent(*sc.ExamDate, sc.eventStartsOn, sc.eventEndsOn); msg != "" {
		r.OK = false
		r.Problems = append(r.Problems, "Tanggal ujian di luar rentang tanggal event")
	}
	return r, nil
}

// incompleteQuestions mengembalikan nomor soal yang belum lengkap (sama
// dengan question.Question.Incomplete): Listening tanpa audio dan label
// gambar yang titiknya belum diatur.
func (s *EventService) incompleteQuestions(ctx context.Context, bankID uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT sequence FROM questions
		WHERE bank_id = $1 AND (
			(question_type = 3 AND coalesce(payload->>'audio_id', '') = '')
			OR (question_type = 16 AND EXISTS (
				SELECT 1 FROM jsonb_array_elements(coalesce(payload->'labels', '[]'::jsonb)) l
				WHERE coalesce((l->>'x')::float8, 0) = 0 AND coalesce((l->>'y')::float8, 0) = 0))
		)
		ORDER BY sequence`, bankID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n int32
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, strconv.Itoa(int(n)))
	}
	return out, rows.Err()
}

// withTx menjalankan fungsi dalam transaksi.
func (s *EventService) withTx(ctx context.Context, fn func(q *gen.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(gen.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// scheduleTargets memeriksa jam mulai, bank soal, dan group target dari form.
func scheduleTargets(in ScheduleInput) (pgtype.Time, uuid.UUID, []uuid.UUID, error) {
	start, err := clockTime(in.StartTime)
	if err != nil {
		return start, uuid.Nil, nil, err
	}
	bankID, err := uuid.Parse(strings.TrimSpace(in.BankID))
	if err != nil {
		return start, uuid.Nil, nil, fmt.Errorf("%w: bank soal wajib dipilih", ErrValidation)
	}
	groupIDs := make([]uuid.UUID, 0, len(in.GroupIDs))
	for _, raw := range in.GroupIDs {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return start, uuid.Nil, nil, fmt.Errorf("%w: group tidak valid", ErrValidation)
		}
		groupIDs = append(groupIDs, id)
	}
	if len(groupIDs) == 0 {
		return start, uuid.Nil, nil, fmt.Errorf("%w: pilih minimal satu target group", ErrValidation)
	}
	return start, bankID, groupIDs, nil
}

// replaceTargets mengganti bank soal dan group target jadwal.
func replaceTargets(ctx context.Context, q *gen.Queries, scheduleID, bankID uuid.UUID, groupIDs []uuid.UUID) error {
	if err := replaceParts(ctx, q, scheduleID, bankID); err != nil {
		return err
	}
	return replaceGroups(ctx, q, scheduleID, groupIDs)
}

// replaceParts mengganti semua part jadwal dengan satu bank soal.
func replaceParts(ctx context.Context, q *gen.Queries, scheduleID, bankID uuid.UUID) error {
	if err := q.ReplaceScheduleParts(ctx, scheduleID); err != nil {
		return err
	}
	err := q.AddSchedulePart(ctx, gen.AddSchedulePartParams{
		ScheduleID: scheduleID, BankID: bankID, Position: 1, Weight: numericFromFloat(1),
	})
	if isForeignKeyViolation(err) {
		return fmt.Errorf("%w: bank soal tidak ditemukan", ErrValidation)
	}
	return err
}

// replaceGroups mengganti group target jadwal.
func replaceGroups(ctx context.Context, q *gen.Queries, scheduleID uuid.UUID, groupIDs []uuid.UUID) error {
	if err := q.ReplaceScheduleGroups(ctx, scheduleID); err != nil {
		return err
	}
	err := q.AddScheduleGroups(ctx, gen.AddScheduleGroupsParams{ScheduleID: scheduleID, Column2: groupIDs})
	if isForeignKeyViolation(err) {
		return fmt.Errorf("%w: group tidak ditemukan", ErrValidation)
	}
	return err
}

// clockTime membaca jam mulai "JJ:MM" (wajib).
func clockTime(raw string) (pgtype.Time, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(raw))
	if err != nil {
		return pgtype.Time{}, fmt.Errorf("%w: jam mulai wajib diisi (JJ:MM)", ErrValidation)
	}
	us := int64(t.Hour())*int64(time.Hour/time.Microsecond) + int64(t.Minute())*int64(time.Minute/time.Microsecond)
	return pgtype.Time{Microseconds: us, Valid: true}, nil
}

// clockText menulis jam mulai sebagai "JJ:MM".
func clockText(t pgtype.Time) string {
	if !t.Valid {
		return ""
	}
	m := t.Microseconds / int64(time.Minute/time.Microsecond)
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// scheduleFromRow mengubah baris sqlc menjadi Schedule.
func scheduleFromRow(
	id, eventID uuid.UUID,
	openSessionID, roomID pgtype.UUID,
	name string,
	durationMin, minSubmitMin int32,
	shuffleQuestions, shuffleOptions, showResult bool,
	isActive bool,
	eventName, sessionName, roomName, groupName string,
	partCount int64,
) Schedule {
	return Schedule{
		ID:               id,
		EventID:          eventID,
		EventName:        eventName,
		OpenSessionID:    uuidPtr(openSessionID),
		SessionName:      sessionName,
		RoomID:           uuidPtr(roomID),
		RoomName:         roomName,
		Name:             name,
		DurationMin:      durationMin,
		MinSubmitMin:     minSubmitMin,
		ShuffleQuestions: shuffleQuestions,
		ShuffleOptions:   shuffleOptions,
		ShowResult:       showResult,
		GroupName:        groupName,
		IsActive:         isActive,
		PartCount:        partCount,
	}
}

// uuidPtr mengubah pgtype.UUID menjadi *uuid.UUID.
func uuidPtr(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	v := uuid.UUID(u.Bytes)
	return &v
}

// pgUUID mengubah uuid.UUID menjadi pgtype.UUID; uuid.Nil menjadi NULL.
func pgUUID(u uuid.UUID) pgtype.UUID {
	if u == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}

// datePtr mengubah pgtype.Date menjadi *time.Time.
func datePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

// timePtr mengubah pgtype.Timestamptz menjadi *time.Time.
func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// optionalDate mengubah string tanggal menjadi pgtype.Date.
func optionalDate(s string) (pgtype.Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

// numericFloat mengubah pgtype.Numeric menjadi float64.
func numericFloat(n pgtype.Numeric) float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return 0
	}
	return f.Float64
}

// numericFromFloat mengubah float64 menjadi pgtype.Numeric.
func numericFromFloat(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(strconv.FormatFloat(f, 'f', 2, 64))
	return n
}
