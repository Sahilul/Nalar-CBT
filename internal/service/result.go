package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

// ErrResultNotFound dikembalikan bila hasil tidak ditemukan.
var ErrResultNotFound = errors.New("hasil tidak ditemukan")

// ResultRow adalah satu baris hasil ujian peserta.
type ResultRow struct {
	AttemptID   uuid.UUID  `json:"attempt_id"`
	StudentID   uuid.UUID  `json:"student_id"`
	ExamNo      string     `json:"exam_no"`
	StudentName string     `json:"student_name"`
	MajorName   string     `json:"major_name"`
	Status      string     `json:"status"`
	Score       *float64   `json:"score"`
	StartedAt   *time.Time `json:"started_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	DeadlineAt  *time.Time `json:"deadline_at"`
	BlurCount   int32      `json:"blur_count"`
}

// ResultDetail adalah detail hasil satu peserta.
type ResultDetail struct {
	ResultRow
	CurrentPart  int32          `json:"current_part"`
	Blocked      bool           `json:"blocked"`
	ScheduleName string         `json:"schedule_name"`
	DurationMin  int32          `json:"duration_min"`
	EventName    string         `json:"event_name"`
	Answers      []AnswerDetail `json:"answers"`
}

// AnswerDetail adalah satu jawaban peserta beserta kunci.
type AnswerDetail struct {
	QuestionID   uuid.UUID       `json:"question_id"`
	PartIndex    int32           `json:"part_index"`
	Answer       json.RawMessage `json:"answer"`
	IsDoubtful   bool            `json:"is_doubtful"`
	UpdatedAt    time.Time       `json:"updated_at"`
	QuestionType int16           `json:"question_type"`
	Payload      json.RawMessage `json:"payload"`
	AnswerKey    json.RawMessage `json:"answer_key"`
	Sequence     int32           `json:"sequence"`
}

// ResultService mengelola hasil ujian.
type ResultService struct {
	q *gen.Queries
}

// NewResultService membuat service hasil.
func NewResultService(q *gen.Queries) *ResultService {
	return &ResultService{q: q}
}

// numericToPtr mengubah pgtype.Numeric menjadi *float64.
func numericToPtr(n pgtype.Numeric) *float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

// tsToPtr mengubah pgtype.Timestamptz menjadi *time.Time.
func tsToPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// ListBySchedule mengembalikan hasil ujian satu jadwal.
func (s *ResultService) ListBySchedule(ctx context.Context, scheduleID uuid.UUID, limit, offset int32) ([]ResultRow, int64, error) {
	rows, err := s.q.ListScheduleResults(ctx, gen.ListScheduleResultsParams{
		ScheduleID: scheduleID,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountScheduleResults(ctx, scheduleID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]ResultRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, ResultRow{
			AttemptID:   r.AttemptID,
			StudentID:   r.StudentID,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName.String,
			Status:      r.Status,
			Score:       numericToPtr(r.Score),
			StartedAt:   tsToPtr(r.StartedAt),
			SubmittedAt: tsToPtr(r.SubmittedAt),
			DeadlineAt:  tsToPtr(r.DeadlineAt),
			BlurCount:   r.BlurCount,
		})
	}
	return out, total, nil
}

// Detail mengembalikan detail hasil satu attempt.
func (s *ResultService) Detail(ctx context.Context, attemptID uuid.UUID) (ResultDetail, error) {
	row, err := s.q.GetAttemptDetail(ctx, attemptID)
	if err != nil {
		return ResultDetail{}, ErrResultNotFound
	}
	answers, err := s.q.ListAttemptAnswerDetails(ctx, attemptID)
	if err != nil {
		return ResultDetail{}, err
	}
	out := ResultDetail{
		ResultRow: ResultRow{
			AttemptID:   row.AttemptID,
			StudentID:   row.StudentID,
			ExamNo:      row.ExamNo,
			StudentName: row.StudentName,
			MajorName:   row.MajorName.String,
			Status:      row.Status,
			Score:       numericToPtr(row.Score),
			StartedAt:   tsToPtr(row.StartedAt),
			SubmittedAt: tsToPtr(row.SubmittedAt),
			DeadlineAt:  tsToPtr(row.DeadlineAt),
			BlurCount:   row.BlurCount,
		},
		CurrentPart:  row.CurrentPart,
		Blocked:      row.Blocked,
		ScheduleName: row.ScheduleName,
		DurationMin:  row.DurationMin,
		EventName:    row.EventName,
		Answers:      make([]AnswerDetail, 0, len(answers)),
	}
	for _, a := range answers {
		out.Answers = append(out.Answers, AnswerDetail{
			QuestionID:   a.QuestionID,
			PartIndex:    a.PartIndex,
			Answer:       json.RawMessage(a.Answer),
			IsDoubtful:   a.IsDoubtful,
			UpdatedAt:    a.UpdatedAt,
			QuestionType: a.QuestionType,
			Payload:      json.RawMessage(a.Payload),
			AnswerKey:    json.RawMessage(a.AnswerKey),
			Sequence:     a.Sequence,
		})
	}
	return out, nil
}

// RosterRow adalah satu peserta jadwal beserta hasilnya (bila sudah ikut).
// State: "done" (punya nilai), "pending" (dikumpulkan, menunggu koreksi),
// "running" (sedang mengerjakan), "absent" (belum ikut).
type RosterRow struct {
	AttemptID   *uuid.UUID `json:"attempt_id"`
	StudentID   uuid.UUID  `json:"student_id"`
	ExamNo      string     `json:"exam_no"`
	StudentName string     `json:"student_name"`
	MajorName   string     `json:"major_name"`
	RoomName    string     `json:"room_name"`
	Status      string     `json:"status"`
	State       string     `json:"state"`
	Score       *float64   `json:"score"`
	StartedAt   *time.Time `json:"started_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	BlurCount   int32      `json:"blur_count"`
	TryNo       int32      `json:"try_no"` // percobaan (ulang otomatis); 1 bila tidak mengulang
	// AIPending: jawaban uraian masih menunggu Koreksi AI.
	AIPending bool `json:"ai_pending,omitempty"`
}

// ResultSummary merangkum hasil satu jadwal.
type ResultSummary struct {
	Registered int      `json:"registered"`
	Finished   int      `json:"finished"`
	Pending    int      `json:"pending"`
	Running    int      `json:"running"`
	Absent     int      `json:"absent"`
	Average    *float64 `json:"average"`
	Highest    *float64 `json:"highest"`
	Lowest     *float64 `json:"lowest"`
	// Bins adalah banyaknya nilai per puluhan: 0-9, 10-19, ..., 90-100.
	Bins [10]int `json:"bins"`
}

// Roster mengembalikan semua peserta jadwal beserta hasilnya.
func (s *ResultService) Roster(ctx context.Context, scheduleID uuid.UUID) ([]RosterRow, error) {
	rows, err := s.q.ListScheduleRoster(ctx, scheduleID)
	if err != nil {
		return nil, err
	}
	out := make([]RosterRow, 0, len(rows))
	for _, r := range rows {
		row := RosterRow{
			StudentID: r.StudentID, ExamNo: r.ExamNo, StudentName: r.StudentName,
			MajorName: r.MajorName, RoomName: r.RoomName, Status: r.Status,
			Score: numericToPtr(r.Score), StartedAt: tsToPtr(r.StartedAt), SubmittedAt: tsToPtr(r.SubmittedAt),
			BlurCount: r.BlurCount, TryNo: r.TryNo, AIPending: r.AiPending,
		}
		if r.AttemptID.Valid {
			id := uuid.UUID(r.AttemptID.Bytes)
			row.AttemptID = &id
		}
		row.State = rosterState(row.Status, row.Score)
		out = append(out, row)
	}
	return out, nil
}

func rosterState(status string, score *float64) string {
	switch status {
	case "submitted", "graded":
		if score != nil {
			return "done"
		}
		return "pending"
	case "in_progress", "paused", "transition", "blocked":
		return "running"
	}
	return "absent"
}

// Summarize menghitung ringkasan hasil dari daftar peserta.
func Summarize(rows []RosterRow) ResultSummary {
	var sum ResultSummary
	var total float64
	for _, r := range rows {
		sum.Registered++
		switch r.State {
		case "done":
			sum.Finished++
			v := *r.Score
			total += v
			sum.Bins[min(max(int(v/10), 0), 9)]++
			if sum.Highest == nil || v > *sum.Highest {
				h := v
				sum.Highest = &h
			}
			if sum.Lowest == nil || v < *sum.Lowest {
				l := v
				sum.Lowest = &l
			}
		case "pending":
			sum.Pending++
		case "running":
			sum.Running++
		default:
			sum.Absent++
		}
	}
	if sum.Finished > 0 {
		avg := math.Round(total/float64(sum.Finished)*100) / 100
		sum.Average = &avg
	}
	return sum
}
