package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
)

// ErrNotCorrectable dikembalikan bila pengguna bukan pengoreksi matpel.
var ErrNotCorrectable = errors.New("tidak berhak mengoreksi")

// CorrectableBank adalah bank soal yang bisa dikoreksi pengguna.
type CorrectableBank struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	SubjectID   uuid.UUID `json:"subject_id"`
	SubjectName string    `json:"subject_name"`
}

// EssayAnswer adalah satu jawaban esai yang perlu dikoreksi.
type EssayAnswer struct {
	AttemptID    uuid.UUID       `json:"attempt_id"`
	QuestionID   uuid.UUID       `json:"question_id"`
	Answer       json.RawMessage `json:"answer"`
	UpdatedAt    time.Time       `json:"updated_at"`
	QuestionType int16           `json:"question_type"`
	Payload      json.RawMessage `json:"payload"`
	AnswerKey    json.RawMessage `json:"answer_key"`
	StudentID    uuid.UUID       `json:"student_id"`
	ExamNo       string          `json:"exam_no"`
	StudentName  string          `json:"student_name"`
	ScheduleID   uuid.UUID       `json:"schedule_id"`
	ScheduleName string          `json:"schedule_name"`
}

// EssayReviewRow adalah log koreksi satu jawaban.
type EssayReviewRow struct {
	ID           uuid.UUID  `json:"id"`
	AttemptID    uuid.UUID  `json:"attempt_id"`
	QuestionID   uuid.UUID  `json:"question_id"`
	ReviewerID   *uuid.UUID `json:"reviewer_id"`
	ReviewerName string     `json:"reviewer_name"`
	Score        float64    `json:"score"`
	Note         string     `json:"note"`
	Agreed       bool       `json:"agreed"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// CorrectionService mengelola koreksi esai manual.
type CorrectionService struct {
	q *gen.Queries
}

// NewCorrectionService membuat service koreksi.
func NewCorrectionService(q *gen.Queries) *CorrectionService {
	return &CorrectionService{q: q}
}

// essayTypes adalah tipe soal yang dikoreksi manual (lihat question.Type.IsManual).
var essayTypes = func() []int16 {
	var out []int16
	for _, t := range question.AllTypes() {
		if t.IsManual() {
			out = append(out, int16(t))
		}
	}
	return out
}()

// ListBanks mengembalikan bank soal yang bisa dikoreksi pengguna.
func (s *CorrectionService) ListBanks(ctx context.Context, userID uuid.UUID) ([]CorrectableBank, error) {
	rows, err := s.q.ListCorrectableBanks(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]CorrectableBank, 0, len(rows))
	for _, r := range rows {
		out = append(out, CorrectableBank{
			ID:          r.ID,
			Code:        r.Code,
			Name:        r.Name,
			SubjectID:   r.SubjectID,
			SubjectName: r.SubjectName,
		})
	}
	return out, nil
}

// ListAnswers mengembalikan jawaban esai pada satu jadwal.
func (s *CorrectionService) ListAnswers(ctx context.Context, scheduleID uuid.UUID, limit, offset int32) ([]EssayAnswer, int64, error) {
	rows, err := s.q.ListEssayAnswers(ctx, gen.ListEssayAnswersParams{
		ScheduleID: scheduleID,
		Column2:    essayTypes,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountEssayAnswers(ctx, gen.CountEssayAnswersParams{
		ScheduleID: scheduleID,
		Column2:    essayTypes,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]EssayAnswer, 0, len(rows))
	for _, r := range rows {
		out = append(out, EssayAnswer{
			AttemptID:    r.AttemptID,
			QuestionID:   r.QuestionID,
			Answer:       json.RawMessage(r.Answer),
			UpdatedAt:    r.UpdatedAt,
			QuestionType: r.QuestionType,
			Payload:      json.RawMessage(r.Payload),
			AnswerKey:    json.RawMessage(r.AnswerKey),
			StudentID:    r.StudentID,
			ExamNo:       r.ExamNo,
			StudentName:  r.StudentName,
			ScheduleID:   r.ScheduleID,
			ScheduleName: r.ScheduleName,
		})
	}
	return out, total, nil
}

// SaveReview menyimpan nilai manual satu jawaban esai.
func (s *CorrectionService) SaveReview(ctx context.Context, attemptID, questionID, reviewerID uuid.UUID, score float64, note string, agreed bool) (EssayReviewRow, error) {
	row, err := s.q.UpsertEssayReview(ctx, gen.UpsertEssayReviewParams{
		AttemptID:  attemptID,
		QuestionID: questionID,
		ReviewerID: pgtype.UUID{Bytes: reviewerID, Valid: true},
		Score:      numericFromFloat(score),
		Note:       note,
		Agreed:     agreed,
	})
	if err != nil {
		return EssayReviewRow{}, err
	}
	return EssayReviewRow{
		ID:         row.ID,
		AttemptID:  row.AttemptID,
		QuestionID: row.QuestionID,
		Score:      score,
		Note:       row.Note,
		Agreed:     row.Agreed,
		UpdatedAt:  row.UpdatedAt,
	}, nil
}

// ListReviews mengembalikan log koreksi untuk satu attempt.
func (s *CorrectionService) ListReviews(ctx context.Context, attemptID uuid.UUID) ([]EssayReviewRow, error) {
	rows, err := s.q.ListEssayReviews(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	out := make([]EssayReviewRow, 0, len(rows))
	for _, r := range rows {
		var rid *uuid.UUID
		if r.ReviewerID.Valid {
			id := uuid.UUID(r.ReviewerID.Bytes)
			rid = &id
		}
		var score float64
		if f, ferr := r.Score.Float64Value(); ferr == nil && f.Valid {
			score = f.Float64
		}
		out = append(out, EssayReviewRow{
			ID:           r.ID,
			AttemptID:    r.AttemptID,
			QuestionID:   r.QuestionID,
			ReviewerID:   rid,
			ReviewerName: r.ReviewerName.String,
			Score:        score,
			Note:         r.Note,
			Agreed:       r.Agreed,
			UpdatedAt:    r.UpdatedAt,
		})
	}
	return out, nil
}
