package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
)

// MonitorRow adalah satu baris peserta pada monitor ujian. Peserta yang
// belum memulai ikut tampil dengan status not_started dan AttemptID nil.
type MonitorRow struct {
	ScheduleID  uuid.UUID  `json:"schedule_id"`
	PartTotal   int        `json:"part_total"`
	AttemptID   *uuid.UUID `json:"attempt_id"`
	StudentID   uuid.UUID  `json:"student_id"`
	ExamNo      string     `json:"exam_no"`
	StudentName string     `json:"student_name"`
	RoomName    string     `json:"room_name"`
	SessionID   *uuid.UUID `json:"session_id"`
	SessionName string     `json:"session_name"`
	Status      string     `json:"status"`
	CurrentPart int32      `json:"current_part"`
	BlurCount   int32      `json:"blur_count"`
	Blocked     bool       `json:"blocked"`
	Score       *float64   `json:"score"`
	StartedAt   *time.Time `json:"started_at"`
	DeadlineAt  *time.Time `json:"deadline_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	// TryNo adalah percobaan berjalan (ulang otomatis). RetakeState kosong
	// bila jadwal tanpa ulang otomatis atau belum dinilai; selain itu salah
	// satu attempt.RetakeStatus (passed, can_retake, exhausted, stopped).
	TryNo       int32  `json:"try_no"`
	RetakeState string `json:"retake_state,omitempty"`
	// AIPending: jawaban uraian masih menunggu Koreksi AI.
	AIPending bool `json:"ai_pending,omitempty"`
}

// monitorRetake menghitung keadaan ulang otomatis satu baris Monitor.
func monitorRetake(enabled bool, kkm pgtype.Numeric, maxRetakes int32, status string, score *float64, tryNo int32, stopped bool) string {
	if !enabled || !kkm.Valid || status != string(attempt.StatusGraded) || score == nil {
		return ""
	}
	return string(attempt.RetakeState(*score, numericFloat(kkm), int(tryNo), int(maxRetakes), stopped).Status)
}

// MonitorSummary merangkum jumlah peserta per status pada satu jadwal.
type MonitorSummary struct {
	ScheduleID uuid.UUID        `json:"schedule_id"`
	Total      int64            `json:"total"`
	PartTotal  int              `json:"part_total"`
	ByStatus   map[string]int64 `json:"by_status"`
	Rows       []MonitorRow     `json:"rows"`
	At         time.Time        `json:"at"`
}

// MonitorService menyediakan data pemantauan ujian.
type MonitorService struct {
	q *gen.Queries
}

// NewMonitorService membuat service monitor.
func NewMonitorService(q *gen.Queries) *MonitorService {
	return &MonitorService{q: q}
}

// Snapshot mengambil semua peserta jadwal (termasuk yang belum mulai) dan
// ringkasan status dalam satu permintaan.
func (s *MonitorService) Snapshot(ctx context.Context, scheduleID uuid.UUID) (MonitorSummary, error) {
	rows, err := s.q.ListMonitorRows(ctx, scheduleID)
	if err != nil {
		return MonitorSummary{}, err
	}
	parts, err := s.q.CountScheduleParts(ctx, scheduleID)
	if err != nil {
		return MonitorSummary{}, err
	}
	out := MonitorSummary{
		ScheduleID: scheduleID,
		PartTotal:  int(parts),
		ByStatus:   make(map[string]int64),
		Rows:       make([]MonitorRow, 0, len(rows)),
		At:         time.Now(),
	}
	for _, r := range rows {
		row := MonitorRow{
			ScheduleID:  scheduleID,
			PartTotal:   int(parts),
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			RoomName:    r.RoomName,
			SessionID:   uuidPtr(r.SessionID),
			SessionName: r.SessionName,
			Status:      r.Status,
			CurrentPart: r.CurrentPart,
			BlurCount:   r.BlurCount,
			Blocked:     r.Blocked,
			StartedAt:   timePtr(r.StartedAt),
			DeadlineAt:  timePtr(r.DeadlineAt),
			SubmittedAt: timePtr(r.SubmittedAt),
			UpdatedAt:   timePtr(r.UpdatedAt),
		}
		if r.AttemptID.Valid {
			id := uuid.UUID(r.AttemptID.Bytes)
			row.AttemptID = &id
		}
		if v, verr := r.Score.Float64Value(); verr == nil && v.Valid {
			f := v.Float64
			row.Score = &f
		}
		row.TryNo, row.AIPending = r.TryNo, r.AiPending
		row.RetakeState = monitorRetake(r.RetakeEnabled, r.Kkm, r.MaxRetakes, r.Status, row.Score, r.TryNo, r.RetakeStopped)
		out.Rows = append(out.Rows, row)
		out.ByStatus[r.Status]++
		out.Total++
	}
	return out, nil
}

// Rows mengambil baris Monitor untuk attempt tertentu (untuk pembaruan langsung).
func (s *MonitorService) Rows(ctx context.Context, attemptIDs []uuid.UUID) ([]MonitorRow, error) {
	rows, err := s.q.ListMonitorRowsByAttempts(ctx, attemptIDs)
	if err != nil {
		return nil, err
	}
	out := make([]MonitorRow, 0, len(rows))
	for _, r := range rows {
		id := r.AttemptID
		row := MonitorRow{
			ScheduleID:  r.ScheduleID,
			PartTotal:   int(r.PartTotal),
			AttemptID:   &id,
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			RoomName:    r.RoomName,
			SessionID:   uuidPtr(r.SessionID),
			SessionName: r.SessionName,
			Status:      r.Status,
			CurrentPart: r.CurrentPart,
			BlurCount:   r.BlurCount,
			Blocked:     r.Blocked,
			StartedAt:   timePtr(r.StartedAt),
			DeadlineAt:  timePtr(r.DeadlineAt),
			SubmittedAt: timePtr(r.SubmittedAt),
			UpdatedAt:   &r.UpdatedAt,
		}
		if v, verr := r.Score.Float64Value(); verr == nil && v.Valid {
			f := v.Float64
			row.Score = &f
		}
		row.TryNo, row.AIPending = r.TryNo, r.AiPending
		row.RetakeState = monitorRetake(r.RetakeEnabled, r.Kkm, r.MaxRetakes, r.Status, row.Score, r.TryNo, r.RetakeStopped)
		out = append(out, row)
	}
	return out, nil
}

// MonitorSchedule adalah jadwal yang tampil di Monitor gabungan.
type MonitorSchedule struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	EventName   string    `json:"event_name"`
	SessionName string    `json:"session_name"`
}

// RunningSchedules mengembalikan jadwal yang sedang berlangsung: aktif dan
// sedang buka, atau masih punya peserta yang mengerjakan.
func (s *MonitorService) RunningSchedules(ctx context.Context) ([]MonitorSchedule, error) {
	rows, err := s.q.ListRunningScheduleIDs(ctx, Today())
	if err != nil {
		return nil, err
	}
	out := make([]MonitorSchedule, 0, len(rows))
	for _, r := range rows {
		out = append(out, MonitorSchedule{ID: r.ID, Name: r.Name, EventName: r.EventName, SessionName: r.SessionName})
	}
	return out, nil
}

// SnapshotMany menggabungkan snapshot beberapa jadwal menjadi satu daftar.
func (s *MonitorService) SnapshotMany(ctx context.Context, ids []uuid.UUID) (MonitorSummary, error) {
	out := MonitorSummary{ByStatus: make(map[string]int64), Rows: []MonitorRow{}, At: time.Now()}
	for _, id := range ids {
		one, err := s.Snapshot(ctx, id)
		if err != nil {
			return MonitorSummary{}, err
		}
		out.Rows = append(out.Rows, one.Rows...)
		for k, v := range one.ByStatus {
			out.ByStatus[k] += v
		}
		out.Total += one.Total
	}
	return out, nil
}

// ResetAttempt mengembalikan attempt ke keadaan belum mulai.
func (s *MonitorService) ResetAttempt(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.ResetAttempt(ctx, attemptID)
}

// UnblockAttempt membuka blokir attempt dan mengosongkan hitungan blur.
func (s *MonitorService) UnblockAttempt(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.UnblockAttempt(ctx, attemptID)
}

// ExtendDeadline memperpanjang deadline attempt sebesar durasi tertentu.
func (s *MonitorService) ExtendDeadline(ctx context.Context, attemptID uuid.UUID, d time.Duration) error {
	var iv pgtype.Interval
	iv.Microseconds = d.Microseconds()
	iv.Valid = true
	return s.q.ExtendAttemptDeadline(ctx, gen.ExtendAttemptDeadlineParams{
		ID:      attemptID,
		Column2: iv,
	})
}

// ScheduleMessage adalah satu pesan pengawas yang pernah dikirim ke peserta jadwal.
type ScheduleMessage struct {
	ID         uuid.UUID `json:"id"`
	ScheduleID uuid.UUID `json:"schedule_id"`
	Message    string    `json:"message"`
	SentAt     time.Time `json:"sent_at"`
	SentByName string    `json:"sent_by_name"`
}

// SaveMessage menyimpan pesan ke riwayat jadwal. sentBy boleh uuid.Nil.
func (s *MonitorService) SaveMessage(ctx context.Context, scheduleID, sentBy uuid.UUID, text string) error {
	var by pgtype.UUID
	if sentBy != uuid.Nil {
		by = pgtype.UUID{Bytes: sentBy, Valid: true}
	}
	return s.q.InsertScheduleMessage(ctx, gen.InsertScheduleMessageParams{ScheduleID: scheduleID, Message: text, SentBy: by})
}

// Messages mengembalikan 50 pesan terakhir satu jadwal, terbaru di atas.
func (s *MonitorService) Messages(ctx context.Context, scheduleID uuid.UUID) ([]ScheduleMessage, error) {
	rows, err := s.q.ListScheduleMessages(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleMessage, 0, len(rows))
	for _, r := range rows {
		out = append(out, ScheduleMessage{ID: r.ID, ScheduleID: scheduleID, Message: r.Message, SentAt: r.SentAt, SentByName: r.SentByName})
	}
	return out, nil
}

// MessagesMany mengembalikan 50 pesan terakhir dari beberapa jadwal sekaligus.
func (s *MonitorService) MessagesMany(ctx context.Context, ids []uuid.UUID) ([]ScheduleMessage, error) {
	rows, err := s.q.ListScheduleMessagesMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleMessage, 0, len(rows))
	for _, r := range rows {
		out = append(out, ScheduleMessage{ID: r.ID, ScheduleID: r.ScheduleID, Message: r.Message, SentAt: r.SentAt, SentByName: r.SentByName})
	}
	return out, nil
}
