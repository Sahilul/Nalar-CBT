package service

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
	"nalar/internal/domain/question"
	"nalar/internal/exam"
)

// ErrExamLocked dikembalikan bila jadwal belum siap.
var ErrExamLocked = errors.New("ujian belum dapat dimulai")

// Attempt adalah attempt ujian yang dipakai lapisan API.
type Attempt struct {
	ID          uuid.UUID
	ScheduleID  uuid.UUID
	StudentID   uuid.UUID
	Status      attempt.Status
	Seed        int64
	CurrentPart int32
	StartedAt   *time.Time
	DeadlineAt  *time.Time
	SubmittedAt *time.Time
	PausedAt    *time.Time
	PausedTotal time.Duration
	BlurCount   int32
	Blocked     bool
	Score       *float64
	Version     int64
}

// ExamService mengelola attempt ujian.
type ExamService struct {
	q     *gen.Queries
	pool  *pgxpool.Pool
	store *exam.Store
}

// NewExamService membuat ExamService.
func NewExamService(pool *pgxpool.Pool, store *exam.Store) *ExamService {
	return &ExamService{q: gen.New(pool), pool: pool, store: store}
}

func attemptFromRow(r gen.ExamAttempt) Attempt {
	a := Attempt{
		ID:          r.ID,
		ScheduleID:  r.ScheduleID,
		StudentID:   r.StudentID,
		Status:      attempt.Status(r.Status),
		Seed:        r.Seed,
		CurrentPart: r.CurrentPart,
		BlurCount:   r.BlurCount,
		Blocked:     r.Blocked,
		Version:     r.Version,
	}
	if r.StartedAt.Valid {
		t := r.StartedAt.Time
		a.StartedAt = &t
	}
	if r.DeadlineAt.Valid {
		t := r.DeadlineAt.Time
		a.DeadlineAt = &t
	}
	if r.SubmittedAt.Valid {
		t := r.SubmittedAt.Time
		a.SubmittedAt = &t
	}
	if r.PausedAt.Valid {
		t := r.PausedAt.Time
		a.PausedAt = &t
	}
	a.PausedTotal = time.Duration(r.PausedTotalMs) * time.Millisecond
	if r.Score.Valid {
		f, _ := r.Score.Float64Value()
		v := f.Float64
		a.Score = &v
	}
	return a
}

// EnsureAttempt membuat atau mengambil attempt peserta untuk jadwal.
func (s *ExamService) EnsureAttempt(ctx context.Context, scheduleID, studentID uuid.UUID) (Attempt, error) {
	row, err := s.q.CreateAttempt(ctx, gen.CreateAttemptParams{
		ScheduleID: scheduleID,
		StudentID:  studentID,
		Seed:       seedFor(scheduleID, studentID),
	})
	if err != nil {
		return Attempt{}, err
	}
	return attemptFromRow(row), nil
}

// GetAttempt mengambil attempt berdasarkan ID.
func (s *ExamService) GetAttempt(ctx context.Context, id uuid.UUID) (Attempt, error) {
	row, err := s.q.GetAttempt(ctx, id)
	if err != nil {
		return Attempt{}, err
	}
	return attemptFromRow(row), nil
}

// StartAttempt memulai attempt dan menyimpan state ke DB.
func (s *ExamService) StartAttempt(ctx context.Context, id uuid.UUID, duration, minSubmit time.Duration) (Attempt, error) {
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		return Attempt{}, err
	}
	state := attempt.Attempt{
		Status:    cur.Status,
		MinSubmit: minSubmit,
		Duration:  duration,
	}
	if cur.StartedAt != nil {
		state.StartedAt = *cur.StartedAt
	}
	if cur.DeadlineAt != nil {
		state.DeadlineAt = *cur.DeadlineAt
	}
	next, err := attempt.Apply(state, attempt.EventStart, time.Now())
	if err != nil {
		return Attempt{}, err
	}
	if err := s.saveState(ctx, id, next); err != nil {
		return Attempt{}, err
	}
	return s.GetAttempt(ctx, id)
}

// ApplyEvent menerapkan event state machine ke attempt.
func (s *ExamService) ApplyEvent(ctx context.Context, id uuid.UUID, ev attempt.Event, minSubmit time.Duration) (Attempt, error) {
	return s.applyEvent(ctx, id, ev, attempt.Attempt{MinSubmit: minSubmit})
}

// ApplyBlur mencatat kehilangan fokus dan memblokir attempt bila auto-block
// aktif dan jumlah blur melebihi maxBlur.
func (s *ExamService) ApplyBlur(ctx context.Context, id uuid.UUID, autoBlock bool, maxBlur int) (Attempt, error) {
	return s.applyEvent(ctx, id, attempt.EventBlur, attempt.Attempt{AutoBlock: autoBlock, MaxCounterOut: maxBlur})
}

func (s *ExamService) applyEvent(ctx context.Context, id uuid.UUID, ev attempt.Event, opts attempt.Attempt) (Attempt, error) {
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		return Attempt{}, err
	}
	state := attempt.Attempt{
		Status:        cur.Status,
		MinSubmit:     opts.MinSubmit,
		AutoBlock:     opts.AutoBlock,
		MaxCounterOut: opts.MaxCounterOut,
		BlurCount:     int(cur.BlurCount),
		Blocked:       cur.Blocked,
		CurrentPart:   int(cur.CurrentPart),
		PausedTotal:   cur.PausedTotal,
	}
	if cur.PausedAt != nil {
		state.PausedAt = *cur.PausedAt
	}
	if cur.SubmittedAt != nil {
		state.SubmittedAt = *cur.SubmittedAt
	}
	if cur.StartedAt != nil {
		state.StartedAt = *cur.StartedAt
	}
	if cur.DeadlineAt != nil {
		state.DeadlineAt = *cur.DeadlineAt
	}
	next, err := attempt.Apply(state, ev, time.Now())
	if err != nil {
		return Attempt{}, err
	}
	if err := s.saveState(ctx, id, next); err != nil {
		return Attempt{}, err
	}
	if err := s.q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
		AttemptID: id,
		Kind:      string(ev),
		Payload:   []byte("{}"),
	}); err != nil {
		return Attempt{}, err
	}
	return s.GetAttempt(ctx, id)
}

func (s *ExamService) saveState(ctx context.Context, id uuid.UUID, st attempt.Attempt) error {
	return s.q.UpdateAttemptState(ctx, gen.UpdateAttemptStateParams{
		ID:            id,
		Status:        string(st.Status),
		CurrentPart:   int32(st.CurrentPart), //nolint:gosec // part kecil
		StartedAt:     tsPtr(st.StartedAt),
		DeadlineAt:    tsPtr(st.DeadlineAt),
		PausedTotalMs: st.PausedTotal.Milliseconds(),
		PausedAt:      tsPtr(st.PausedAt),
		SubmittedAt:   tsPtr(st.SubmittedAt),
		BlurCount:     int32(st.BlurCount), //nolint:gosec // counter kecil
		Blocked:       st.Blocked,
	})
}

func tsPtr(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// seedFor menghasilkan seed deterministik dari attempt.
func seedFor(scheduleID, studentID uuid.UUID) int64 {
	h := fnv.New64a()
	_, _ = h.Write(scheduleID[:])
	_, _ = h.Write(studentID[:])
	return int64(h.Sum64()) //nolint:gosec // seed acak, bukan nilai kripto
}

// RandomSeed menghasilkan seed acak.
func RandomSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().UnixNano()
	}
	return int64(binary.BigEndian.Uint64(b[:])) //nolint:gosec // seed acak
}

// SaveAnswer menyimpan jawaban ke Redis Stream (jalur panas).
func (s *ExamService) SaveAnswer(ctx context.Context, attemptID, questionID uuid.UUID, partIndex int, answer json.RawMessage, doubtful bool, version int64) error {
	return s.store.PushAutosave(ctx, exam.AutosaveEntry{
		AttemptID:  attemptID.String(),
		QuestionID: questionID.String(),
		PartIndex:  partIndex,
		Answer:     answer,
		Doubtful:   doubtful,
		Version:    version,
		At:         time.Now(),
	})
}

// FlushAnswers menulis entri autosave ke Postgres (dipakai worker).
func (s *ExamService) FlushAnswers(ctx context.Context, entries []exam.AutosaveEntry) error {
	for _, e := range entries {
		attemptID, err := uuid.Parse(e.AttemptID)
		if err != nil {
			continue
		}
		questionID, err := uuid.Parse(e.QuestionID)
		if err != nil {
			continue
		}
		if err := s.q.UpsertAnswer(ctx, gen.UpsertAnswerParams{
			AttemptID:  attemptID,
			QuestionID: questionID,
			PartIndex:  int32(e.PartIndex), //nolint:gosec // part kecil
			Answer:     e.Answer,
			IsDoubtful: e.Doubtful,
			Version:    e.Version,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Answer adalah jawaban peserta.
type Answer struct {
	QuestionID uuid.UUID
	PartIndex  int32
	Answer     json.RawMessage
	Doubtful   bool
	Version    int64
}

// ListAnswers mengambil jawaban tersimpan dari Postgres.
func (s *ExamService) ListAnswers(ctx context.Context, attemptID uuid.UUID) ([]Answer, error) {
	rows, err := s.q.ListAnswers(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	out := make([]Answer, 0, len(rows))
	for _, r := range rows {
		out = append(out, Answer{
			QuestionID: r.QuestionID,
			PartIndex:  r.PartIndex,
			Answer:     r.Answer,
			Doubtful:   r.IsDoubtful,
			Version:    r.Version,
		})
	}
	return out, nil
}

// ExpiredAttempt adalah attempt yang lewat deadline.
type ExpiredAttempt struct {
	ID         uuid.UUID
	ScheduleID uuid.UUID
	StudentID  uuid.UUID
	Status     string
}

// ListExpiredAttempts mengambil attempt yang sudah lewat deadline.
func (s *ExamService) ListExpiredAttempts(ctx context.Context, limit int32) ([]ExpiredAttempt, error) {
	rows, err := s.q.ListExpiredAttempts(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ExpiredAttempt, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExpiredAttempt{
			ID:         r.ID,
			ScheduleID: r.ScheduleID,
			StudentID:  r.StudentID,
			Status:     r.Status,
		})
	}
	return out, nil
}

// NormalizeExamNo membersihkan nomor ujian dari input peserta.
func NormalizeExamNo(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// ExamParticipant adalah identitas peserta yang login.
type ExamParticipant struct {
	ID       uuid.UUID
	ExamNo   string
	Name     string
	IsActive bool
}

// ErrLoginFailed dikembalikan bila nomor ujian/password salah.
var ErrLoginFailed = errors.New("nomor ujian atau password salah")

// ErrInactive dikembalikan bila peserta nonaktif.
var ErrInactive = errors.New("peserta tidak aktif")

// LoginParticipant memverifikasi nomor ujian dan password peserta.
func (s *ExamService) LoginParticipant(ctx context.Context, examNo, password string) (ExamParticipant, error) {
	no := NormalizeExamNo(examNo)
	row, err := s.q.GetStudentByExamNo(ctx, no)
	if err != nil {
		return ExamParticipant{}, ErrLoginFailed
	}
	ok, err := auth.VerifyPassword(password, row.PasswordHash)
	if err != nil || !ok {
		return ExamParticipant{}, ErrLoginFailed
	}
	if !row.IsActive {
		return ExamParticipant{}, ErrInactive
	}
	return ExamParticipant{ID: row.ID, ExamNo: row.ExamNo, Name: row.Name, IsActive: row.IsActive}, nil
}

// TodaySchedule adalah jadwal peserta hari ini.
type TodaySchedule struct {
	ID           uuid.UUID
	Name         string
	EventName    string
	SessionName  string
	RoomName     string
	DurationMin  int32
	MinSubmitMin int32
	UseToken     bool
	IsActive     bool
	ShowResult   bool
	PartCount    int64
	StartsAt     *time.Time
	EndsAt       *time.Time
	// OpensAt/ClosesAt adalah jam sesi; nil bila jadwal tanpa sesi.
	OpensAt  *time.Time
	ClosesAt *time.Time
	Attempt  *Attempt
}

// ListTodaySchedules mengambil jadwal peserta hari ini beserta attempt-nya.
func (s *ExamService) ListTodaySchedules(ctx context.Context, studentID uuid.UUID) ([]TodaySchedule, error) {
	rows, err := s.q.ListStudentSchedulesToday(ctx, studentID)
	if err != nil {
		return nil, err
	}
	out := make([]TodaySchedule, 0, len(rows))
	for _, r := range rows {
		ts := TodaySchedule{
			ID:           r.ID,
			Name:         r.Name,
			EventName:    r.EventName,
			SessionName:  r.SessionName,
			RoomName:     r.RoomName,
			DurationMin:  r.DurationMin,
			MinSubmitMin: r.MinSubmitMin,
			UseToken:     r.UseToken,
			OpensAt:      timePtr(r.SessionStartsAt),
			ClosesAt:     timePtr(r.SessionEndsAt),
			IsActive:     r.IsActive,
			ShowResult:   r.ShowResult,
			PartCount:    r.PartCount,
		}
		if r.StartsOn.Valid {
			t := r.StartsOn.Time
			ts.StartsAt = &t
		}
		if r.EndsOn.Valid {
			t := r.EndsOn.Time
			ts.EndsAt = &t
		}
		if att, err := s.q.GetAttemptByScheduleStudent(ctx, gen.GetAttemptByScheduleStudentParams{
			ScheduleID: r.ID,
			StudentID:  studentID,
		}); err == nil {
			a := attemptFromRow(att)
			ts.Attempt = &a
		}
		out = append(out, ts)
	}
	return out, nil
}

// ErrTokenInvalid dikembalikan bila token salah.
var ErrTokenInvalid = errors.New("token tidak valid")

// ErrTokenExpired dikembalikan bila token kedaluwarsa.
var ErrTokenExpired = errors.New("token kedaluwarsa")

// ValidateToken memeriksa token jadwal.
func (s *ExamService) ValidateToken(ctx context.Context, scheduleID uuid.UUID, token string) error {
	row, err := s.q.GetExamSchedule(ctx, scheduleID)
	if err != nil {
		return ErrTokenInvalid
	}
	if !row.UseToken {
		return nil
	}
	// Token wajib tetapi belum dibuat atau sudah dicabut.
	if row.Token == "" {
		return ErrTokenInvalid
	}
	if !strings.EqualFold(strings.TrimSpace(token), row.Token) {
		return ErrTokenInvalid
	}
	if row.TokenExpiresAt.Valid && time.Now().After(row.TokenExpiresAt.Time) {
		return ErrTokenExpired
	}
	return nil
}

// ScheduleConfig adalah konfigurasi jadwal untuk memulai ujian.
type ScheduleConfig struct {
	ID            uuid.UUID
	Name          string
	DurationMin   int32
	MinSubmitMin  int32
	ShuffleQ      bool
	ShuffleOpt    bool
	ShowResult    bool
	IsActive      bool
	TransitionSec int32
	AllowVoid     bool
	UseToken      bool
	OpensAt       *time.Time
	ClosesAt      *time.Time
}

// GetScheduleConfig mengambil konfigurasi jadwal.
func (s *ExamService) GetScheduleConfig(ctx context.Context, scheduleID uuid.UUID) (ScheduleConfig, error) {
	row, err := s.q.GetExamSchedule(ctx, scheduleID)
	if err != nil {
		return ScheduleConfig{}, err
	}
	return ScheduleConfig{
		ID:            row.ID,
		Name:          row.Name,
		DurationMin:   row.DurationMin,
		MinSubmitMin:  row.MinSubmitMin,
		ShuffleQ:      row.ShuffleQuestions,
		ShuffleOpt:    row.ShuffleOptions,
		ShowResult:    row.ShowResult,
		IsActive:      row.IsActive,
		TransitionSec: row.TransitionSec,
		AllowVoid:     row.AllowVoid,
		UseToken:      row.UseToken,
		OpensAt:       timePtr(row.SessionStartsAt),
		ClosesAt:      timePtr(row.SessionEndsAt),
	}, nil
}

// BuildPaket menyusun paket soal jadwal dari DB lalu menyimpannya ke Redis.
func (s *ExamService) BuildPaket(ctx context.Context, scheduleID uuid.UUID, ttl time.Duration) (exam.Paket, error) {
	parts, err := s.q.ListScheduleParts(ctx, scheduleID)
	if err != nil {
		return exam.Paket{}, err
	}
	paket := exam.Paket{ScheduleID: scheduleID.String(), BuiltAt: time.Now()}
	for i, p := range parts {
		weight, _ := p.Weight.Float64Value()
		pp := exam.PaketPart{
			Index:    i,
			BankID:   p.BankID.String(),
			BankName: p.BankName,
			Weight:   weight.Float64,
		}
		qs, err := s.q.ListQuestionsForPaket(ctx, p.BankID)
		if err != nil {
			return exam.Paket{}, err
		}
		for _, q := range qs {
			pp.Questions = append(pp.Questions, exam.PaketQuestion{
				ID:      q.ID.String(),
				Type:    q.QuestionType,
				Payload: json.RawMessage(q.Payload),
			})
		}
		paket.Parts = append(paket.Parts, pp)
	}
	if err := s.store.SavePaket(ctx, paket, ttl); err != nil {
		return exam.Paket{}, err
	}
	return paket, nil
}

// GetPaket mengambil paket soal dari Redis, membangun bila belum ada.
func (s *ExamService) GetPaket(ctx context.Context, scheduleID uuid.UUID, ttl time.Duration) (exam.Paket, error) {
	paket, err := s.store.GetPaket(ctx, scheduleID.String())
	if err == nil {
		return paket, nil
	}
	if !errors.Is(err, exam.ErrNotFound) {
		return exam.Paket{}, err
	}
	return s.BuildPaket(ctx, scheduleID, ttl)
}

// InvalidatePaket menghapus cache paket untuk jadwal tertentu.
func (s *ExamService) InvalidatePaket(ctx context.Context, scheduleIDs ...uuid.UUID) error {
	ids := make([]string, 0, len(scheduleIDs))
	for _, id := range scheduleIDs {
		ids = append(ids, id.String())
	}
	return s.store.InvalidatePaket(ctx, ids...)
}

// InvalidatePaketByBank menghapus cache paket semua jadwal yang memakai bank.
func (s *ExamService) InvalidatePaketByBank(ctx context.Context, bankID uuid.UUID) error {
	ids, err := s.q.ListScheduleIDsByBank(ctx, bankID)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return s.InvalidatePaket(ctx, ids...)
}

// Grade menghitung nilai attempt dari jawaban tersimpan.
//
// Bobot part dipakai sebagai persentase; nilai akhir dinormalisasi 0-100.
// Soal manual (esai) dilewati dan ditandai perlu koreksi.
func (s *ExamService) Grade(ctx context.Context, attemptID uuid.UUID) (float64, bool, error) {
	att, err := s.GetAttempt(ctx, attemptID)
	if err != nil {
		return 0, false, err
	}
	answers, err := s.ListAnswers(ctx, attemptID)
	if err != nil {
		return 0, false, err
	}
	parts, err := s.q.ListScheduleParts(ctx, att.ScheduleID)
	if err != nil {
		return 0, false, err
	}
	// Kumpulkan soal yang dijawab.
	ids := make([]uuid.UUID, 0, len(answers))
	for _, a := range answers {
		ids = append(ids, a.QuestionID)
	}
	questions := map[uuid.UUID]gen.ListQuestionsForGradingRow{}
	if len(ids) > 0 {
		rows, qerr := s.q.ListQuestionsForGrading(ctx, ids)
		if qerr != nil {
			return 0, false, qerr
		}
		for _, r := range rows {
			questions[r.ID] = r
		}
	}
	// Nilai koreksi manual (skala 0-100), ambil yang terbaru per soal.
	reviewRows, err := s.q.ListEssayReviews(ctx, attemptID)
	if err != nil {
		return 0, false, err
	}
	reviews := make(map[uuid.UUID]float64, len(reviewRows))
	for _, r := range reviewRows {
		if _, seen := reviews[r.QuestionID]; seen {
			continue
		}
		if f, ferr := r.Score.Float64Value(); ferr == nil && f.Valid {
			reviews[r.QuestionID] = f.Float64
		}
	}
	// Hitung per part.
	partScore := make(map[int32]float64)
	partMax := make(map[int32]float64)
	needsManual := false
	for _, a := range answers {
		row, ok := questions[a.QuestionID]
		if !ok {
			continue
		}
		// Payload tidak diperlukan untuk penilaian, jadi kunci jawaban
		// di-unmarshal langsung tanpa melewati validasi payload.
		q := question.Question{
			Type:          question.Type(row.QuestionType),
			AbsoluteEval:  row.AbsoluteEval,
			CaseSensitive: row.CaseSensitive,
		}
		if len(row.AnswerKey) > 0 {
			if jerr := json.Unmarshal(row.AnswerKey, &q.AnswerKey); jerr != nil {
				continue
			}
		}
		var ans question.Answer
		if len(a.Answer) > 0 {
			if jerr := json.Unmarshal(a.Answer, &ans); jerr != nil {
				continue
			}
		}
		scorer := question.Scorer{Point: 1}
		res := scorer.Score(q, ans)
		if res.Manual {
			rv, reviewed := reviews[a.QuestionID]
			if !reviewed {
				needsManual = true
				continue
			}
			res.Score = math.Min(math.Max(rv, 0), 100) / 100
		}
		partMax[a.PartIndex] += 1
		partScore[a.PartIndex] += res.Score
	}
	// Normalisasi berbobot.
	var total, weightSum float64
	for _, p := range parts {
		w, _ := p.Weight.Float64Value()
		weight := w.Float64
		if weight <= 0 {
			weight = 1
		}
		idx := p.Position - 1
		max := partMax[idx]
		if max <= 0 {
			continue
		}
		total += (partScore[idx] / max) * weight
		weightSum += weight
	}
	score := 0.0
	if weightSum > 0 {
		score = total / weightSum * 100
	}
	if !needsManual {
		if err := s.q.SetAttemptScore(ctx, gen.SetAttemptScoreParams{
			ID:    attemptID,
			Score: numericFromFloat(score),
		}); err != nil {
			return 0, false, err
		}
	}
	return score, needsManual, nil
}

// ErrAttemptNotFound dikembalikan bila attempt tidak ada.
var ErrAttemptNotFound = errors.New("attempt tidak ditemukan")

// WrapNotFound membungkus error menjadi pesan yang ramah.
func WrapNotFound(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrAttemptNotFound, err)
}
