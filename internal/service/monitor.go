package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

// MonitorRow adalah satu baris peserta pada monitor ujian.
type MonitorRow struct {
	AttemptID   uuid.UUID  `json:"attempt_id"`
	StudentID   uuid.UUID  `json:"student_id"`
	ExamNo      string     `json:"exam_no"`
	StudentName string     `json:"student_name"`
	Status      string     `json:"status"`
	CurrentPart int32      `json:"current_part"`
	BlurCount   int32      `json:"blur_count"`
	Blocked     bool       `json:"blocked"`
	Score       *float64   `json:"score"`
	StartedAt   *time.Time `json:"started_at"`
	DeadlineAt  *time.Time `json:"deadline_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// MonitorSummary merangkum jumlah attempt per status pada satu jadwal.
type MonitorSummary struct {
	ScheduleID uuid.UUID        `json:"schedule_id"`
	Total      int64            `json:"total"`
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

// Snapshot mengambil daftar attempt dan ringkasan status untuk satu jadwal.
func (s *MonitorService) Snapshot(ctx context.Context, scheduleID uuid.UUID) (MonitorSummary, error) {
	rows, err := s.q.ListAttemptsBySchedule(ctx, scheduleID)
	if err != nil {
		return MonitorSummary{}, err
	}
	out := MonitorSummary{
		ScheduleID: scheduleID,
		ByStatus:   make(map[string]int64),
		Rows:       make([]MonitorRow, 0, len(rows)),
		At:         time.Now(),
	}
	for _, r := range rows {
		row := MonitorRow{
			AttemptID:   r.ID,
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			Status:      r.Status,
			CurrentPart: r.CurrentPart,
			BlurCount:   r.BlurCount,
			Blocked:     r.Blocked,
			UpdatedAt:   r.UpdatedAt,
		}
		if v, verr := r.Score.Float64Value(); verr == nil && v.Valid {
			f := v.Float64
			row.Score = &f
		}
		if r.StartedAt.Valid {
			t := r.StartedAt.Time
			row.StartedAt = &t
		}
		if r.DeadlineAt.Valid {
			t := r.DeadlineAt.Time
			row.DeadlineAt = &t
		}
		if r.SubmittedAt.Valid {
			t := r.SubmittedAt.Time
			row.SubmittedAt = &t
		}
		out.Rows = append(out.Rows, row)
		out.ByStatus[r.Status]++
		out.Total++
	}
	return out, nil
}

// ResetAttempt mengembalikan attempt ke keadaan belum mulai.
func (s *MonitorService) ResetAttempt(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.ResetAttempt(ctx, attemptID)
}

// NotStartedRow adalah peserta yang belum memulai ujian.
type NotStartedRow struct {
	StudentID uuid.UUID `json:"student_id"`
	ExamNo    string    `json:"exam_no"`
	Name      string    `json:"name"`
}

// ListNotStarted mengembalikan peserta jadwal yang belum punya attempt.
func (s *MonitorService) ListNotStarted(ctx context.Context, scheduleID uuid.UUID) ([]NotStartedRow, error) {
	rows, err := s.q.ListScheduleStudentsWithoutAttempt(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]NotStartedRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, NotStartedRow{StudentID: r.ID, ExamNo: r.ExamNo, Name: r.Name})
	}
	return out, nil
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
