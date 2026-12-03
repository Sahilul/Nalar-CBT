package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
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
	SessionCount  int64      `json:"session_count"`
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

// Session adalah sesi ujian.
type Session struct {
	ID        uuid.UUID `json:"id"`
	EventID   uuid.UUID `json:"event_id"`
	Name      string    `json:"name"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	IsDefault bool      `json:"is_default"`
}

// Schedule adalah jadwal ujian.
type Schedule struct {
	ID               uuid.UUID  `json:"id"`
	EventID          uuid.UUID  `json:"event_id"`
	EventName        string     `json:"event_name"`
	SessionID        *uuid.UUID `json:"session_id,omitempty"`
	SessionName      string     `json:"session_name"`
	RoomID           *uuid.UUID `json:"room_id,omitempty"`
	RoomName         string     `json:"room_name"`
	Name             string     `json:"name"`
	DurationMin      int32      `json:"duration_min"`
	MinSubmitMin     int32      `json:"min_submit_min"`
	ShuffleQuestions bool       `json:"shuffle_questions"`
	ShuffleOptions   bool       `json:"shuffle_options"`
	ShowResult       bool       `json:"show_result"`
	Token            string     `json:"token"`
	TokenExpiresAt   *time.Time `json:"token_expires_at,omitempty"`
	TargetGroupID    *uuid.UUID `json:"target_group_id,omitempty"`
	GroupName        string     `json:"group_name"`
	IsActive         bool       `json:"is_active"`
	PartCount        int64      `json:"part_count"`
	TransitionSec    int32      `json:"transition_sec"`
	AllowVoid        bool       `json:"allow_void"`
	UseToken         bool       `json:"use_token"`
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
	SessionID        string
	RoomID           string
	Name             string
	DurationMin      int32
	MinSubmitMin     int32
	ShuffleQuestions bool
	ShuffleOptions   bool
	ShowResult       bool
	TargetGroupID    string
	IsActive         bool
	TransitionSec    int32
	AllowVoid        bool
	UseToken         bool
	Parts            []SchedulePartInput
	StudentIDs       []string
}

// SchedulePartInput adalah satu part jadwal.
type SchedulePartInput struct {
	BankID   string
	Position int32
	Weight   float64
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
}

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
			SessionCount:  r.SessionCount,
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
		SessionCount:  r.SessionCount,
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

// DeleteEvents menghapus event beserta isinya.
func (s *EventService) DeleteEvents(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteEvents(ctx, ids)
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
	RoomName    string
	SessionName string
	SeatNo      int32
}

// ListParticipants mengambil peserta event, opsional difilter per ruang.
func (s *EventService) ListParticipants(ctx context.Context, eventID, roomID uuid.UUID) ([]Participant, error) {
	rows, err := s.q.ListEventParticipants(ctx, gen.ListEventParticipantsParams{
		EventID: eventID,
		Column2: roomID,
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
			RoomName:    r.RoomName,
			SessionName: r.SessionName,
			SeatNo:      r.SeatNo,
		})
	}
	return out, nil
}

// AddRoomMembersByExamNo menambahkan peserta ke ruang berdasarkan nomor ujian.
// Mengembalikan jumlah yang ditambahkan dan daftar nomor ujian yang tidak ditemukan.
func (s *EventService) AddRoomMembersByExamNo(ctx context.Context, roomID uuid.UUID, examNos []string) (int, []string, error) {
	clean := make([]string, 0, len(examNos))
	seen := map[string]bool{}
	for _, n := range examNos {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, n)
	}
	if len(clean) == 0 {
		return 0, nil, nil
	}
	rows, err := s.q.ListStudentIDsByExamNo(ctx, clean)
	if err != nil {
		return 0, nil, err
	}
	found := map[string]bool{}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		found[r.ExamNo] = true
		ids = append(ids, r.ID)
	}
	missing := make([]string, 0)
	for _, n := range clean {
		if !found[n] {
			missing = append(missing, n)
		}
	}
	if len(ids) == 0 {
		return 0, missing, nil
	}
	if err := s.q.AddRoomMembers(ctx, gen.AddRoomMembersParams{RoomID: roomID, Column2: ids}); err != nil {
		return 0, missing, err
	}
	return len(ids), missing, nil
}

// CopySession menyalin sesi ke event yang sama dengan nama baru.
func (s *EventService) CopySession(ctx context.Context, id uuid.UUID, name string) (uuid.UUID, error) {
	src, err := s.q.GetEventSession(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = src.Name + " (salinan)"
	}
	row, err := s.q.CreateEventSession(ctx, gen.CreateEventSessionParams{
		EventID:   src.EventID,
		Name:      name,
		StartsAt:  src.StartsAt,
		EndsAt:    src.EndsAt,
		IsDefault: false,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return row.ID, nil
}

// AddRoomMembers menambahkan peserta ke ruang.
func (s *EventService) AddRoomMembers(ctx context.Context, roomID uuid.UUID, studentIDs []uuid.UUID) error {
	if len(studentIDs) == 0 {
		return nil
	}
	return s.q.AddRoomMembers(ctx, gen.AddRoomMembersParams{
		RoomID:  roomID,
		Column2: studentIDs,
	})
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

// ListSessions mengembalikan sesi milik event.
func (s *EventService) ListSessions(ctx context.Context, eventID uuid.UUID) ([]Session, error) {
	rows, err := s.q.ListEventSessions(ctx, eventID)
	if err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(rows))
	for _, r := range rows {
		out = append(out, Session{
			ID:        r.ID,
			EventID:   r.EventID,
			Name:      r.Name,
			StartsAt:  r.StartsAt,
			EndsAt:    r.EndsAt,
			IsDefault: r.IsDefault,
		})
	}
	return out, nil
}

// GetSession mengambil satu sesi.
func (s *EventService) GetSession(ctx context.Context, id uuid.UUID) (Session, error) {
	r, err := s.q.GetEventSession(ctx, id)
	if err != nil {
		return Session{}, err
	}
	return Session{
		ID:        r.ID,
		EventID:   r.EventID,
		Name:      r.Name,
		StartsAt:  r.StartsAt,
		EndsAt:    r.EndsAt,
		IsDefault: r.IsDefault,
	}, nil
}

// CreateSession membuat sesi baru.
func (s *EventService) CreateSession(ctx context.Context, eventID uuid.UUID, name, startsAt, endsAt string, isDefault bool) (uuid.UUID, error) {
	if strings.TrimSpace(name) == "" {
		return uuid.Nil, fmt.Errorf("%w: nama sesi wajib diisi", ErrValidation)
	}
	st, err := parseTime(startsAt)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: waktu mulai tidak valid", ErrValidation)
	}
	en, err := parseTime(endsAt)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: waktu selesai tidak valid", ErrValidation)
	}
	if !en.After(st) {
		return uuid.Nil, fmt.Errorf("%w: waktu selesai harus setelah waktu mulai", ErrValidation)
	}
	if isDefault {
		if err := s.q.ClearDefaultSession(ctx, eventID); err != nil {
			return uuid.Nil, err
		}
	}
	r, err := s.q.CreateEventSession(ctx, gen.CreateEventSessionParams{
		EventID:   eventID,
		Name:      strings.TrimSpace(name),
		StartsAt:  st,
		EndsAt:    en,
		IsDefault: isDefault,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return r.ID, nil
}

// UpdateSession mengubah sesi.
func (s *EventService) UpdateSession(ctx context.Context, id uuid.UUID, name, startsAt, endsAt string, isDefault bool) error {
	st, err := parseTime(startsAt)
	if err != nil {
		return fmt.Errorf("%w: waktu mulai tidak valid", ErrValidation)
	}
	en, err := parseTime(endsAt)
	if err != nil {
		return fmt.Errorf("%w: waktu selesai tidak valid", ErrValidation)
	}
	if !en.After(st) {
		return fmt.Errorf("%w: waktu selesai harus setelah waktu mulai", ErrValidation)
	}
	return s.q.UpdateEventSession(ctx, gen.UpdateEventSessionParams{
		ID:        id,
		Name:      strings.TrimSpace(name),
		StartsAt:  st,
		EndsAt:    en,
		IsDefault: isDefault,
	})
}

// DeleteSessions menghapus sesi.
func (s *EventService) DeleteSessions(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.DeleteEventSessions(ctx, ids)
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
			r.ID, r.EventID, r.SessionID, r.RoomID, r.Name, r.DurationMin, r.MinSubmitMin,
			r.ShuffleQuestions, r.ShuffleOptions, r.ShowResult, r.Token, r.TokenExpiresAt,
			r.TargetGroupID, r.IsActive, r.EventName, r.SessionName, r.RoomName, r.GroupName, r.PartCount,
		)
		sc.TransitionSec, sc.AllowVoid, sc.UseToken = r.TransitionSec, r.AllowVoid, r.UseToken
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
		r.ID, r.EventID, r.SessionID, r.RoomID, r.Name, r.DurationMin, r.MinSubmitMin,
		r.ShuffleQuestions, r.ShuffleOptions, r.ShowResult, r.Token, r.TokenExpiresAt,
		r.TargetGroupID, r.IsActive, r.EventName, r.SessionName, r.RoomName, r.GroupName, r.PartCount,
	)
	sc.TransitionSec, sc.AllowVoid, sc.UseToken = r.TransitionSec, r.AllowVoid, r.UseToken
	return &sc, nil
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
	sessionID, err := optionalUUID(in.SessionID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: sesi tidak valid", ErrValidation)
	}
	roomID, err := optionalUUID(in.RoomID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: ruang tidak valid", ErrValidation)
	}
	groupID, err := optionalUUID(in.TargetGroupID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: group tidak valid", ErrValidation)
	}
	var newID uuid.UUID
	err = s.withTx(ctx, func(q *gen.Queries) error {
		r, err := q.CreateExamSchedule(ctx, gen.CreateExamScheduleParams{
			EventID:          eventID,
			SessionID:        pgUUID(sessionID),
			RoomID:           pgUUID(roomID),
			Name:             strings.TrimSpace(in.Name),
			DurationMin:      in.DurationMin,
			MinSubmitMin:     in.MinSubmitMin,
			ShuffleQuestions: in.ShuffleQuestions,
			ShuffleOptions:   in.ShuffleOptions,
			ShowResult:       in.ShowResult,
			TargetGroupID:    pgUUID(groupID),
			IsActive:         in.IsActive,
			TransitionSec:    max(in.TransitionSec, 0),
			AllowVoid:        in.AllowVoid,
			UseToken:         in.UseToken,
		})
		if err != nil {
			return err
		}
		newID = r.ID
		if err := replaceParts(ctx, q, newID, in.Parts); err != nil {
			return err
		}
		return replaceStudents(ctx, q, newID, in.StudentIDs)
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
	sessionID, err := optionalUUID(in.SessionID)
	if err != nil {
		return fmt.Errorf("%w: sesi tidak valid", ErrValidation)
	}
	roomID, err := optionalUUID(in.RoomID)
	if err != nil {
		return fmt.Errorf("%w: ruang tidak valid", ErrValidation)
	}
	groupID, err := optionalUUID(in.TargetGroupID)
	if err != nil {
		return fmt.Errorf("%w: group tidak valid", ErrValidation)
	}
	return s.withTx(ctx, func(q *gen.Queries) error {
		if err := q.UpdateExamSchedule(ctx, gen.UpdateExamScheduleParams{
			ID:               id,
			SessionID:        pgUUID(sessionID),
			RoomID:           pgUUID(roomID),
			Name:             strings.TrimSpace(in.Name),
			DurationMin:      in.DurationMin,
			MinSubmitMin:     in.MinSubmitMin,
			ShuffleQuestions: in.ShuffleQuestions,
			ShuffleOptions:   in.ShuffleOptions,
			ShowResult:       in.ShowResult,
			TargetGroupID:    pgUUID(groupID),
			IsActive:         in.IsActive,
			TransitionSec:    max(in.TransitionSec, 0),
			AllowVoid:        in.AllowVoid,
			UseToken:         in.UseToken,
		}); err != nil {
			return err
		}
		if err := replaceParts(ctx, q, id, in.Parts); err != nil {
			return err
		}
		return replaceStudents(ctx, q, id, in.StudentIDs)
	})
}

// DeleteSchedules menghapus jadwal.
func (s *EventService) DeleteSchedules(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	busy, err := s.q.ListSchedulesWithWork(ctx, ids)
	if err != nil {
		return err
	}
	if len(busy) > 0 {
		return fmt.Errorf("%w: Jadwal sudah dikerjakan peserta dan tidak dapat dihapus: %s", ErrValidation, strings.Join(busy, ", "))
	}
	return s.q.DeleteExamSchedules(ctx, ids)
}

// TransferSchedules memindahkan jadwal ke event (dan sesi) lain. Ruang
// dikosongkan karena ruang terikat pada event asal.
func (s *EventService) TransferSchedules(ctx context.Context, ids []uuid.UUID, eventID uuid.UUID, sessionID string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if _, err := s.q.GetEvent(ctx, eventID); err != nil {
		return 0, fmt.Errorf("%w: event tujuan tidak ditemukan", ErrValidation)
	}
	sid, err := optionalUUID(sessionID)
	if err != nil {
		return 0, fmt.Errorf("%w: sesi tidak valid", ErrValidation)
	}
	return s.q.TransferExamSchedules(ctx, gen.TransferExamSchedulesParams{
		Column1: ids, EventID: eventID, SessionID: pgUUID(sid),
	})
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
	students, err := s.ListScheduleStudents(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	in := ScheduleInput{
		EventID:          src.EventID.String(),
		Name:             src.Name + " (salinan)",
		DurationMin:      src.DurationMin,
		MinSubmitMin:     src.MinSubmitMin,
		ShuffleQuestions: src.ShuffleQuestions,
		ShuffleOptions:   src.ShuffleOptions,
		ShowResult:       src.ShowResult,
		IsActive:         src.IsActive,
		TransitionSec:    src.TransitionSec,
		AllowVoid:        src.AllowVoid,
		UseToken:         src.UseToken,
	}
	if src.SessionID != nil {
		in.SessionID = src.SessionID.String()
	}
	if src.RoomID != nil {
		in.RoomID = src.RoomID.String()
	}
	if src.TargetGroupID != nil {
		in.TargetGroupID = src.TargetGroupID.String()
	}
	for _, p := range parts {
		in.Parts = append(in.Parts, SchedulePartInput{
			BankID:   p.BankID.String(),
			Position: p.Position,
			Weight:   p.Weight,
		})
	}
	for _, st := range students {
		in.StudentIDs = append(in.StudentIDs, st.StudentID.String())
	}
	return s.CreateSchedule(ctx, in)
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

// ListScheduleStudents mengembalikan target peserta jadwal.
func (s *EventService) ListScheduleStudents(ctx context.Context, scheduleID uuid.UUID) ([]RoomMember, error) {
	rows, err := s.q.ListScheduleStudents(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]RoomMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, RoomMember{
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
		})
	}
	return out, nil
}

// AddScheduleStudentsByExamNo menambahkan target peserta jadwal berdasarkan nomor ujian.
func (s *EventService) AddScheduleStudentsByExamNo(ctx context.Context, scheduleID uuid.UUID, examNos []string) (int, []string, error) {
	clean := make([]string, 0, len(examNos))
	seen := map[string]bool{}
	for _, n := range examNos {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, n)
	}
	if len(clean) == 0 {
		return 0, nil, nil
	}
	rows, err := s.q.ListStudentIDsByExamNo(ctx, clean)
	if err != nil {
		return 0, nil, err
	}
	found := map[string]bool{}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		found[r.ExamNo] = true
		ids = append(ids, r.ID)
	}
	missing := make([]string, 0)
	for _, n := range clean {
		if !found[n] {
			missing = append(missing, n)
		}
	}
	if len(ids) == 0 {
		return 0, missing, nil
	}
	if err := s.q.AddScheduleStudents(ctx, gen.AddScheduleStudentsParams{
		ScheduleID: scheduleID,
		Column2:    ids,
	}); err != nil {
		return 0, missing, err
	}
	return len(ids), missing, nil
}

// GenerateToken membuat token ujian baru dengan masa berlaku.
// Token lama yang masih aktif otomatis tergantikan; riwayat dicatat di
// schedule_tokens.
func (s *EventService) GenerateToken(ctx context.Context, id uuid.UUID, ttl time.Duration, by uuid.UUID) (string, time.Time, error) {
	token, err := randomToken(6)
	if err != nil {
		return "", time.Time{}, err
	}
	expires := time.Now().Add(ttl)
	if err := s.q.SetExamScheduleToken(ctx, gen.SetExamScheduleTokenParams{
		ID:             id,
		Token:          token,
		TokenExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
	}); err != nil {
		return "", time.Time{}, err
	}
	if err := s.q.InsertScheduleToken(ctx, gen.InsertScheduleTokenParams{
		ScheduleID: id,
		Token:      token,
		CreatedBy:  pgtype.UUID{Bytes: by, Valid: by != uuid.Nil},
		ExpiresAt:  expires,
	}); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// CountTokenUse menambah hitungan pemakaian token (best effort).
func (s *EventService) CountTokenUse(ctx context.Context, scheduleID uuid.UUID, token string) {
	_ = s.q.IncrementScheduleTokenUse(ctx, gen.IncrementScheduleTokenUseParams{
		ScheduleID: scheduleID,
		Token:      strings.TrimSpace(token),
	})
}

// RevokeToken mencabut token aktif jadwal.
func (s *EventService) RevokeToken(ctx context.Context, id uuid.UUID) error {
	return s.q.RevokeScheduleToken(ctx, id)
}

// TokenLog adalah satu riwayat token.
type TokenLog struct {
	ScheduleName string
	Token        string
	CreatedBy    string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	UsedCount    int32
}

// RecentTokens mengembalikan riwayat token terbaru.
func (s *EventService) RecentTokens(ctx context.Context, limit int32) ([]TokenLog, error) {
	rows, err := s.q.ListRecentScheduleTokens(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TokenLog, 0, len(rows))
	for _, r := range rows {
		l := TokenLog{ScheduleName: r.ScheduleName, Token: r.Token, CreatedBy: r.CreatedByName,
			CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, UsedCount: r.UsedCount}
		if r.RevokedAt.Valid {
			t := r.RevokedAt.Time
			l.RevokedAt = &t
		}
		out = append(out, l)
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
	students, err := s.ListScheduleStudents(ctx, id)
	if err != nil {
		return Readiness{}, err
	}
	r := Readiness{OK: true}
	if len(parts) == 0 {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memiliki bank soal")
	}
	for _, p := range parts {
		if !p.IsLocked {
			r.OK = false
			r.Problems = append(r.Problems, fmt.Sprintf("Bank soal %s belum dikunci", p.BankCode))
		}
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
	if sc.TargetGroupID == nil && len(students) == 0 {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memiliki target peserta")
	}
	if sc.SessionID == nil {
		r.OK = false
		r.Problems = append(r.Problems, "Jadwal belum memilih sesi")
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

// replaceParts mengganti seluruh part jadwal.
func replaceParts(ctx context.Context, q *gen.Queries, scheduleID uuid.UUID, parts []SchedulePartInput) error {
	if err := q.ReplaceScheduleParts(ctx, scheduleID); err != nil {
		return err
	}
	for i, p := range parts {
		bankID, err := uuid.Parse(p.BankID)
		if err != nil {
			return fmt.Errorf("%w: bank soal tidak valid", ErrValidation)
		}
		pos := p.Position
		if pos == 0 {
			pos = int32(i + 1) //nolint:gosec // jumlah part terbatas
		}
		weight := p.Weight
		if weight <= 0 {
			weight = 1
		}
		if err := q.AddSchedulePart(ctx, gen.AddSchedulePartParams{
			ScheduleID: scheduleID,
			BankID:     bankID,
			Position:   pos,
			Weight:     numericFromFloat(weight),
		}); err != nil {
			return err
		}
	}
	return nil
}

// replaceStudents mengganti seluruh target peserta jadwal.
func replaceStudents(ctx context.Context, q *gen.Queries, scheduleID uuid.UUID, ids []string) error {
	if err := q.ReplaceScheduleStudents(ctx, scheduleID); err != nil {
		return err
	}
	for _, raw := range ids {
		studentID, err := uuid.Parse(raw)
		if err != nil {
			return fmt.Errorf("%w: peserta tidak valid", ErrValidation)
		}
		if err := q.AddScheduleStudent(ctx, gen.AddScheduleStudentParams{
			ScheduleID: scheduleID,
			StudentID:  studentID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// scheduleFromRow mengubah baris sqlc menjadi Schedule.
func scheduleFromRow(
	id, eventID uuid.UUID,
	sessionID, roomID pgtype.UUID,
	name string,
	durationMin, minSubmitMin int32,
	shuffleQuestions, shuffleOptions, showResult bool,
	token string,
	tokenExpiresAt pgtype.Timestamptz,
	targetGroupID pgtype.UUID,
	isActive bool,
	eventName, sessionName, roomName, groupName string,
	partCount int64,
) Schedule {
	return Schedule{
		ID:               id,
		EventID:          eventID,
		EventName:        eventName,
		SessionID:        uuidPtr(sessionID),
		SessionName:      sessionName,
		RoomID:           uuidPtr(roomID),
		RoomName:         roomName,
		Name:             name,
		DurationMin:      durationMin,
		MinSubmitMin:     minSubmitMin,
		ShuffleQuestions: shuffleQuestions,
		ShuffleOptions:   shuffleOptions,
		ShowResult:       showResult,
		Token:            token,
		TokenExpiresAt:   timePtr(tokenExpiresAt),
		TargetGroupID:    uuidPtr(targetGroupID),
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

// randomToken membuat token acak huruf besar dan angka.
func randomToken(n int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	for i := range out {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		out[i] = alphabet[idx.Int64()]
	}
	return string(out), nil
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

// parseTime mengubah string waktu menjadi time.Time.
func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errors.New("waktu kosong")
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("format waktu tidak dikenal")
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
