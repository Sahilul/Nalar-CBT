package service

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	q      *gen.Queries
	pool   *pgxpool.Pool
	store  *exam.Store
	pidx   paketIndexCache
	notify func(ctx context.Context, attemptID uuid.UUID)
}

// SetNotifier memasang fungsi yang dipanggil setiap kali status attempt
// berubah (mulai, keluar layar, pindah bagian, jeda, selesai, dinilai).
// Dipakai Monitor untuk pembaruan langsung. Dijalankan di goroutine sendiri
// supaya permintaan peserta tidak ikut menunggu.
func (s *ExamService) SetNotifier(fn func(ctx context.Context, attemptID uuid.UUID)) { s.notify = fn }

func (s *ExamService) changed(id uuid.UUID) {
	if s.notify == nil {
		return
	}
	fn := s.notify
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		fn(ctx, id)
	}()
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

// EnsureAttempt membuat atau mengambil attempt peserta untuk jadwal. Attempt
// baru menyimpan sesi dan ruang peserta saat itu.
func (s *ExamService) EnsureAttempt(ctx context.Context, scheduleID, studentID uuid.UUID, at Placement) (Attempt, error) {
	row, err := s.q.CreateAttempt(ctx, gen.CreateAttemptParams{
		ScheduleID: scheduleID,
		StudentID:  studentID,
		RoomID:     pgUUID(at.RoomID),
		SessionID:  pgUUID(at.SessionID),
		Seed:       seedFor(scheduleID, studentID),
	})
	if err != nil {
		return Attempt{}, err
	}
	return attemptFromRow(row), nil
}

// FindAttempt mengambil attempt peserta pada jadwal; nil bila belum ada.
func (s *ExamService) FindAttempt(ctx context.Context, scheduleID, studentID uuid.UUID) (*Attempt, error) {
	row, err := s.q.GetAttemptByScheduleStudent(ctx, gen.GetAttemptByScheduleStudentParams{ScheduleID: scheduleID, StudentID: studentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a := attemptFromRow(row)
	return &a, nil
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
	s.changed(id)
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
	if next.Status == attempt.StatusSubmitted {
		// Kunci jawaban agar kiriman yang masih di jalan ditolak secara
		// atomik; penilaian sesudah ini membaca keadaan final.
		if err := s.store.LockAnswers(ctx, id.String()); err != nil {
			return Attempt{}, err
		}
	}
	if err := s.q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
		AttemptID: id,
		Kind:      string(ev),
		Payload:   []byte("{}"),
	}); err != nil {
		return Attempt{}, err
	}
	s.changed(id)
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

// FlushAnswers menulis entri autosave ke Postgres (dipakai worker).
//
// Entri yang dibuat sebelum attempt dimulai (misalnya sisa antrean sebelum
// pengawas mereset attempt) dibuang agar jawaban lama tidak hidup kembali.
func (s *ExamService) FlushAnswers(ctx context.Context, entries []exam.AutosaveEntry) error {
	started := make(map[uuid.UUID]*time.Time)
	for _, e := range entries {
		attemptID, err := uuid.Parse(e.AttemptID)
		if err != nil {
			continue
		}
		st, seen := started[attemptID]
		if !seen {
			att, gerr := s.GetAttempt(ctx, attemptID)
			if gerr != nil {
				started[attemptID] = nil
				continue
			}
			st = att.StartedAt
			started[attemptID] = st
		}
		if st == nil || e.At.Before(*st) {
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

// ListAnswers mengambil jawaban terbaru attempt: Postgres digabung dengan
// cache Redis (yang selalu lebih baru karena Postgres ditulis worker).
func (s *ExamService) ListAnswers(ctx context.Context, attemptID uuid.UUID) ([]Answer, error) {
	db, err := s.listStoredAnswers(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	cached, err := s.store.ListCachedAnswers(ctx, attemptID.String())
	if err != nil {
		return nil, err
	}
	return mergeCachedAnswers(db, cached), nil
}

func (s *ExamService) listStoredAnswers(ctx context.Context, attemptID uuid.UUID) ([]Answer, error) {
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
	RoomName     string
	StartTime    string // JJ:MM
	DurationMin  int32
	MinSubmitMin int32
	UseToken     bool
	ShowResult   bool
	PartCount    int64
	// MySession adalah sesi peserta; OpenSession sesi yang sedang dibuka
	// (kosong = Tertutup). Peserta bisa mulai bila keduanya sama.
	MySessionName   string
	OpenSessionName string
	SessionOpen     bool
	Attempt         *Attempt
}

// ListTodaySchedules mengambil jadwal peserta dengan tanggal ujian hari ini,
// ditambah ujian yang masih berjalan, beserta attempt-nya.
func (s *ExamService) ListTodaySchedules(ctx context.Context, studentID uuid.UUID) ([]TodaySchedule, error) {
	rows, err := s.q.ListStudentSchedulesToday(ctx, gen.ListStudentSchedulesTodayParams{StudentID: studentID, Today: Today()})
	if err != nil {
		return nil, err
	}
	out := make([]TodaySchedule, 0, len(rows))
	for _, r := range rows {
		ts := TodaySchedule{
			ID:              r.ID,
			Name:            r.Name,
			EventName:       r.EventName,
			RoomName:        r.RoomName,
			StartTime:       clockText(r.StartTime),
			DurationMin:     r.DurationMin,
			MinSubmitMin:    r.MinSubmitMin,
			UseToken:        r.UseToken,
			ShowResult:      r.ShowResult,
			PartCount:       r.PartCount,
			MySessionName:   r.MySessionName,
			OpenSessionName: r.OpenSessionName,
			SessionOpen:     r.OpenSessionID.Valid && r.MySessionID.Valid && r.OpenSessionID.Bytes == r.MySessionID.Bytes,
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

// StudentResult adalah ringkasan hasil ujian milik peserta.
type StudentResult struct {
	AttemptID    uuid.UUID
	ScheduleID   uuid.UUID
	ScheduleName string
	EventName    string
	ShowResult   bool
	DurationMin  int32
	Status       string
	Score        *float64
	StartedAt    *time.Time
	SubmittedAt  *time.Time
}

// ListStudentResults mengambil riwayat ujian selesai milik peserta.
func (s *ExamService) ListStudentResults(ctx context.Context, studentID uuid.UUID) ([]StudentResult, error) {
	rows, err := s.q.ListStudentResults(ctx, studentID)
	if err != nil {
		return nil, err
	}
	out := make([]StudentResult, 0, len(rows))
	for _, r := range rows {
		res := StudentResult{
			AttemptID:    r.AttemptID,
			ScheduleID:   r.ScheduleID,
			ScheduleName: r.ScheduleName,
			EventName:    r.EventName,
			ShowResult:   r.ShowResult,
			DurationMin:  r.DurationMin,
			Status:       r.Status,
			StartedAt:    timePtr(r.StartedAt),
			SubmittedAt:  timePtr(r.SubmittedAt),
		}
		if r.Score.Valid {
			f, _ := r.Score.Float64Value()
			if f.Valid {
				v := f.Float64
				res.Score = &v
			}
		}
		out = append(out, res)
	}
	return out, nil
}

// ErrTokenInvalid dikembalikan bila token salah.
var ErrTokenInvalid = errors.New("token tidak valid")

// ErrTokenExpired dikembalikan bila token kedaluwarsa.
var ErrTokenExpired = errors.New("token kedaluwarsa")

// ScheduleUsesToken melaporkan apakah jadwal meminta token ujian global.
func (s *ExamService) ScheduleUsesToken(ctx context.Context, scheduleID uuid.UUID) (bool, error) {
	row, err := s.q.GetExamSchedule(ctx, scheduleID)
	if err != nil {
		return false, ErrTokenInvalid
	}
	return row.UseToken, nil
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
	}, nil
}

// Placement adalah sesi dan ruang peserta untuk satu jadwal.
type Placement struct {
	SessionID       uuid.UUID
	SessionName     string
	OpenSessionID   uuid.UUID // uuid.Nil = jadwal Tertutup
	OpenSessionName string
	RoomID          uuid.UUID
}

// CanStart melaporkan apakah sesi peserta sedang dibuka di jadwal.
func (p Placement) CanStart() bool {
	return p.OpenSessionID != uuid.Nil && p.OpenSessionID == p.SessionID
}

// StudentPlacement mencari sesi peserta (penempatan, atau sesi utama) dan
// ruangnya (anggota ruang di event jadwal, atau ruang jadwal).
func (s *ExamService) StudentPlacement(ctx context.Context, scheduleID, studentID uuid.UUID) (Placement, error) {
	r, err := s.q.GetStudentPlacement(ctx, gen.GetStudentPlacementParams{ScheduleID: scheduleID, StudentID: studentID})
	if err != nil {
		return Placement{}, err
	}
	p := Placement{SessionName: r.SessionName, OpenSessionName: r.OpenSessionName}
	if r.SessionID.Valid {
		p.SessionID = r.SessionID.Bytes
	}
	if r.OpenSessionID.Valid {
		p.OpenSessionID = r.OpenSessionID.Bytes
	}
	if r.RoomID != "" {
		p.RoomID, _ = uuid.Parse(r.RoomID)
	}
	return p, nil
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
	s.pidx.drop(scheduleIDs...)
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
// Penyebut adalah seluruh soal paket (lihat ScoreAttempt). Bila ada esai
// terjawab yang belum dikoreksi, nilai tidak disimpan dan needsManual=true.
func (s *ExamService) Grade(ctx context.Context, attemptID uuid.UUID) (float64, bool, error) {
	res, err := s.Evaluate(ctx, attemptID)
	if err != nil {
		return 0, false, err
	}
	score, needsManual := res.Score, res.NeedsManual
	if !needsManual {
		if err := s.q.SetAttemptScore(ctx, gen.SetAttemptScoreParams{
			ID:    attemptID,
			Score: numericFromFloat(score),
		}); err != nil {
			return 0, false, err
		}
		s.changed(attemptID)
	}
	return score, needsManual, nil
}

// Evaluate menilai attempt tanpa menyimpan: nilai akhir, nilai per part, dan
// skor tiap soal (dipakai Grade dan detail hasil).
func (s *ExamService) Evaluate(ctx context.Context, attemptID uuid.UUID) (GradeResult, error) {
	att, err := s.GetAttempt(ctx, attemptID)
	if err != nil {
		return GradeResult{}, err
	}
	answers, err := s.ListAnswers(ctx, attemptID)
	if err != nil {
		return GradeResult{}, err
	}
	paket, err := s.GetPaket(ctx, att.ScheduleID, DefaultPaketTTL)
	if err != nil {
		return GradeResult{}, err
	}
	// Kunci jawaban seluruh soal paket (bukan hanya yang dijawab).
	ids := make([]uuid.UUID, 0, 64)
	for _, p := range paket.Parts {
		for _, pq := range p.Questions {
			if id, perr := uuid.Parse(pq.ID); perr == nil {
				ids = append(ids, id)
			}
		}
	}
	questions := map[uuid.UUID]gen.ListQuestionsForGradingRow{}
	if len(ids) > 0 {
		rows, qerr := s.q.ListQuestionsForGrading(ctx, ids)
		if qerr != nil {
			return GradeResult{}, qerr
		}
		for _, r := range rows {
			questions[r.ID] = r
		}
	}
	// Nilai koreksi manual (skala 0-100), ambil yang terbaru per soal.
	reviewRows, err := s.q.ListEssayReviews(ctx, attemptID)
	if err != nil {
		return GradeResult{}, err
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
	// Susun paket untuk penilaian; soal tanpa kunci di DB tetap menjadi
	// penyebut (nilai 0) agar soal yang hilang tidak menaikkan nilai.
	gparts := make([]GradePart, 0, len(paket.Parts))
	for _, p := range paket.Parts {
		gp := GradePart{Weight: p.Weight}
		for _, pq := range p.Questions {
			id, perr := uuid.Parse(pq.ID)
			if perr != nil {
				continue
			}
			q := question.Question{Type: question.Type(pq.Type)}
			if row, ok := questions[id]; ok {
				// Payload tidak diperlukan untuk penilaian, jadi kunci
				// jawaban di-unmarshal langsung tanpa validasi payload.
				q.Type = question.Type(row.QuestionType)
				q.AbsoluteEval = row.AbsoluteEval
				q.CaseSensitive = row.CaseSensitive
				if len(row.AnswerKey) > 0 {
					_ = json.Unmarshal(row.AnswerKey, &q.AnswerKey)
				}
			}
			gp.Questions = append(gp.Questions, GradeQuestion{ID: id, Question: q})
		}
		gparts = append(gparts, gp)
	}
	ansMap := make(map[uuid.UUID]json.RawMessage, len(answers))
	for _, a := range answers {
		ansMap[a.QuestionID] = a.Answer
	}
	return ScoreAttempt(gparts, ansMap, reviews), nil
}

// ErrAttemptNotFound dikembalikan bila attempt tidak ada.
var ErrAttemptNotFound = errors.New("attempt tidak ditemukan")

// WrapNotFound membungkus err dengan ErrAttemptNotFound.
func WrapNotFound(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrAttemptNotFound, err)
}
