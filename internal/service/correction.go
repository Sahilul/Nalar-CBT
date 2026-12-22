package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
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
	// Source: "guru" atau "ai". AIFlag dan AIModel hanya untuk nilai AI.
	Source  string `json:"source"`
	AIFlag  string `json:"ai_flag,omitempty"`
	AIModel string `json:"ai_model,omitempty"`
}

// CorrectionService mengelola koreksi esai manual.
type CorrectionService struct {
	q *gen.Queries
}

// NewCorrectionService membuat service koreksi.
func NewCorrectionService(q *gen.Queries) *CorrectionService {
	return &CorrectionService{q: q}
}

// WithQueries mengembalikan service yang memakai q (mis. transaksi dari
// ExamService.WithAttemptLock).
func (s *CorrectionService) WithQueries(q *gen.Queries) *CorrectionService {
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

// ErrStaleReview dikembalikan bila jawaban yang dinilai bukan lagi kiriman
// terakhir peserta (di-reset atau sedang mengulang).
var ErrStaleReview = errors.New("jawaban sudah diganti percobaan lain")

// LockSubmission mengunci attempt dan memastikan kirimannya masih yang
// dilihat korektor. Dipanggil dalam transaksi yang menyimpan nilainya.
func (s *CorrectionService) LockSubmission(ctx context.Context, attemptID uuid.UUID, submittedAt time.Time) error {
	row, err := s.q.LockAttemptSubmission(ctx, attemptID)
	if err != nil {
		return err
	}
	st := attempt.Status(row.Status)
	if (st != attempt.StatusSubmitted && st != attempt.StatusGraded) ||
		!row.SubmittedAt.Valid || !row.SubmittedAt.Time.Equal(submittedAt) {
		return ErrStaleReview
	}
	return nil
}

// SaveReview menyimpan nilai manual satu jawaban esai.
func (s *CorrectionService) SaveReview(ctx context.Context, attemptID, questionID, reviewerID uuid.UUID, score float64, note string, agreed bool) (EssayReviewRow, error) {
	// Koreksi guru (source bawaan 'guru') selalu menang atas nilai AI.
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
			Source:       r.Source,
			AIFlag:       r.AiFlag,
			AIModel:      r.AiModel,
		})
	}
	return out, nil
}

// CorrectionSchedule adalah jadwal yang punya jawaban koreksi manual.
type CorrectionSchedule struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	EventName string    `json:"event_name"`
	Total     int64     `json:"total"`
	Done      int64     `json:"done"`
}

// Schedules mengembalikan jadwal yang perlu/pernah dikoreksi, jadwal dengan
// sisa koreksi di atas. userID nil = semua jadwal (admin/operator).
func (s *CorrectionService) Schedules(ctx context.Context, userID *uuid.UUID) ([]CorrectionSchedule, error) {
	var uid pgtype.UUID
	if userID != nil {
		uid = pgtype.UUID{Bytes: *userID, Valid: true}
	}
	rows, err := s.q.ListCorrectionSchedules(ctx, gen.ListCorrectionSchedulesParams{Types: essayTypes, UserID: uid})
	if err != nil {
		return nil, err
	}
	out := make([]CorrectionSchedule, 0, len(rows))
	for _, r := range rows {
		out = append(out, CorrectionSchedule{ID: r.ID, Name: r.Name, EventName: r.EventName, Total: r.Total, Done: r.Done})
	}
	return out, nil
}

// CanCorrect melaporkan apakah pengguna (guru) boleh mengoreksi jadwal:
// jadwal memakai bank miliknya atau bank mapel yang ia koreksi.
func (s *CorrectionService) CanCorrect(ctx context.Context, scheduleID, userID uuid.UUID) (bool, error) {
	return s.q.CanCorrectSchedule(ctx, gen.CanCorrectScheduleParams{ScheduleID: scheduleID, UserID: userID})
}

// CorrectionQuestion adalah satu soal koreksi manual di jadwal beserta progresnya.
type CorrectionQuestion struct {
	ID           uuid.UUID       `json:"id"`
	Sequence     int32           `json:"sequence"`
	BankCode     string          `json:"bank_code"`
	QuestionType int16           `json:"question_type"`
	Payload      json.RawMessage `json:"payload"`
	AnswerKey    json.RawMessage `json:"answer_key"`
	Total        int             `json:"total"`
	Done         int             `json:"done"`
}

// CorrectionStudent adalah satu peserta yang punya jawaban koreksi manual.
type CorrectionStudent struct {
	ID     uuid.UUID `json:"id"`
	ExamNo string    `json:"exam_no"`
	Name   string    `json:"name"`
	Total  int       `json:"total"`
	Done   int       `json:"done"`
}

// CorrectionItem adalah satu jawaban beserta nilai koreksi terbarunya.
type CorrectionItem struct {
	AttemptID    uuid.UUID       `json:"attempt_id"`
	QuestionID   uuid.UUID       `json:"question_id"`
	StudentID    uuid.UUID       `json:"student_id"`
	ExamNo       string          `json:"exam_no"`
	StudentName  string          `json:"student_name"`
	QuestionType int16           `json:"question_type"`
	Answer       json.RawMessage `json:"answer"`
	Score        *float64        `json:"score"`
	Note         string          `json:"note"`
	ReviewerName string          `json:"reviewer_name"`
	ReviewedAt   *time.Time      `json:"reviewed_at"`
	// SubmittedAt menandai kiriman yang dilihat korektor (lihat LockSubmission).
	SubmittedAt *time.Time `json:"submitted_at"`
	// Source adalah sumber nilai yang berlaku: "guru", "ai", atau kosong.
	Source string `json:"source"`
	// Nilai dan alasan dari AI (tetap ada sebagai rujukan walau guru sudah
	// menilai). AIFlag berisi sebab perlu dicek; AIStatus keadaan pekerjaan
	// AI (queued, running, done, failed, skipped) dan AIError pesannya.
	AIScore  *float64 `json:"ai_score"`
	AINote   string   `json:"ai_note"`
	AIFlag   string   `json:"ai_flag"`
	AIStatus string   `json:"ai_status"`
	AIError  string   `json:"ai_error"`
}

// CorrectionFilter menyaring jawaban koreksi. State: "" semua, "pending"
// belum dikoreksi, "done" sudah, "ai" dinilai AI (belum diubah guru),
// "check" dinilai AI dan perlu dicek, "ai_failed" gagal dinilai AI.
type CorrectionFilter struct {
	QuestionID *uuid.UUID
	StudentID  *uuid.UUID
	State      string
	Limit      int
	Offset     int
}

// CorrectionView adalah isi halaman koreksi satu jadwal: daftar soal dan
// peserta dengan progresnya, progres total, serta jawaban yang tersaring.
type CorrectionView struct {
	Questions []CorrectionQuestion `json:"questions"`
	Students  []CorrectionStudent  `json:"students"`
	Total     int                  `json:"total"`
	Done      int                  `json:"done"`
	// Pending/DoneCount menghitung jawaban dalam saringan soal/peserta (untuk tab).
	PendingCount int `json:"pending_count"`
	DoneCount    int `json:"done_count"`
	// Hitungan saringan Koreksi AI (dalam saringan soal/peserta).
	AICount       int              `json:"ai_count"`
	CheckCount    int              `json:"check_count"`
	AIFailedCount int              `json:"ai_failed_count"`
	Items         []CorrectionItem `json:"items"`
	ItemTotal     int              `json:"item_total"`
}

// View menyusun isi halaman koreksi satu jadwal.
func (s *CorrectionService) View(ctx context.Context, scheduleID uuid.UUID, f CorrectionFilter) (CorrectionView, error) {
	rows, err := s.q.ListCorrectionItems(ctx, gen.ListCorrectionItemsParams{ScheduleID: scheduleID, Types: essayTypes})
	if err != nil {
		return CorrectionView{}, err
	}
	v := CorrectionView{Questions: []CorrectionQuestion{}, Students: []CorrectionStudent{}, Items: []CorrectionItem{}}
	qIdx := map[uuid.UUID]int{}
	sIdx := map[uuid.UUID]int{}
	var picked []CorrectionItem
	for _, r := range rows {
		// Jawaban uraian kosong bernilai 0 tanpa koreksi (aturan manualBlank
		// di penilaian), jadi tidak ditampilkan sebagai "Belum dikoreksi".
		if ans, derr := question.DecodeAnswer(r.Answer); derr == nil && manualBlank(ans) {
			continue
		}
		qi, ok := qIdx[r.QuestionID]
		if !ok {
			qi = len(v.Questions)
			qIdx[r.QuestionID] = qi
			v.Questions = append(v.Questions, CorrectionQuestion{
				ID: r.QuestionID, Sequence: r.Sequence, BankCode: r.BankCode, QuestionType: r.QuestionType,
				Payload: json.RawMessage(r.Payload), AnswerKey: json.RawMessage(r.AnswerKey),
			})
		}
		si, ok := sIdx[r.StudentID]
		if !ok {
			si = len(v.Students)
			sIdx[r.StudentID] = si
			v.Students = append(v.Students, CorrectionStudent{ID: r.StudentID, ExamNo: r.ExamNo, Name: r.StudentName})
		}
		v.Questions[qi].Total++
		v.Students[si].Total++
		v.Total++
		if r.Reviewed {
			v.Questions[qi].Done++
			v.Students[si].Done++
			v.Done++
		}
		if f.QuestionID != nil && *f.QuestionID != r.QuestionID {
			continue
		}
		if f.StudentID != nil && *f.StudentID != r.StudentID {
			continue
		}
		byAI := r.Reviewed && r.ReviewSource == "ai"
		check := byAI && r.AiFlag != ""
		aiFailed := !r.Reviewed && r.AiStatus == "failed"
		if r.Reviewed {
			v.DoneCount++
		} else {
			v.PendingCount++
		}
		if byAI {
			v.AICount++
		}
		if check {
			v.CheckCount++
		}
		if aiFailed {
			v.AIFailedCount++
		}
		switch f.State {
		case "pending":
			if r.Reviewed {
				continue
			}
		case "done":
			if !r.Reviewed {
				continue
			}
		case "ai":
			if !byAI {
				continue
			}
		case "check":
			if !check {
				continue
			}
		case "ai_failed":
			if !aiFailed {
				continue
			}
		}
		it := CorrectionItem{
			AttemptID: r.AttemptID, QuestionID: r.QuestionID, StudentID: r.StudentID,
			ExamNo: r.ExamNo, StudentName: r.StudentName, QuestionType: r.QuestionType,
			Answer: json.RawMessage(r.Answer), SubmittedAt: timePtr(r.SubmittedAt),
		}
		if r.Reviewed {
			if fv, ferr := r.ReviewScore.Float64Value(); ferr == nil && fv.Valid {
				sc := fv.Float64
				it.Score = &sc
			}
			it.Note, it.ReviewerName, it.Source = r.ReviewNote, r.ReviewerName, r.ReviewSource
			at := r.ReviewedAt
			it.ReviewedAt = &at
		}
		if fv, ferr := r.AiScore.Float64Value(); ferr == nil && fv.Valid {
			sc := fv.Float64
			it.AIScore = &sc
			it.AINote, it.AIFlag = r.AiNote, r.AiFlag
		}
		it.AIStatus, it.AIError = r.AiStatus, r.AiError
		picked = append(picked, it)
	}
	sort.SliceStable(v.Students, func(i, j int) bool { return v.Students[i].ExamNo < v.Students[j].ExamNo })
	v.ItemTotal = len(picked)
	if f.Offset < len(picked) {
		end := len(picked)
		if f.Limit > 0 && f.Offset+f.Limit < end {
			end = f.Offset + f.Limit
		}
		v.Items = picked[f.Offset:end]
	}
	return v, nil
}
