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
	// TryNo adalah nomor percobaan berjalan (ulang otomatis); mulai 1.
	TryNo         int32
	RetakeStopped bool
}

// ExamService mengelola attempt ujian.
type ExamService struct {
	q      *gen.Queries
	pool   *pgxpool.Pool
	store  *exam.Store
	pidx   paketIndexCache
	recent recentCache[uuid.UUID, ScheduleView]
	keys   recentCache[uuid.UUID, gradeKey]
	notify *changeBatch
}

// SetNotifier memasang fungsi yang menerima attempt yang statusnya berubah
// (mulai, keluar layar, pindah bagian, jeda, selesai, dinilai). Dipakai Monitor
// untuk pembaruan langsung. Dijalankan di goroutine sendiri supaya permintaan
// peserta tidak ikut menunggu.
func (s *ExamService) SetNotifier(fn func(ctx context.Context, ids []uuid.UUID)) {
	s.notify = &changeBatch{fn: fn}
}

func (s *ExamService) changed(id uuid.UUID) {
	if s.notify != nil {
		s.notify.add(id)
	}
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
		TryNo:       r.TryNo,
		// RetakeStopped: Hentikan ulang di Monitor.
		RetakeStopped: r.RetakeStopped,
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
	return s.applyEvent(ctx, id, attempt.EventStart, attempt.Attempt{MinSubmit: minSubmit, Duration: duration})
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

// ErrAttemptBusy dikembalikan bila attempt terus diubah proses lain sehingga
// event tidak bisa diterapkan setelah beberapa kali mencoba.
var ErrAttemptBusy = errors.New("attempt sedang diubah, coba lagi")

// errVersionConflict menandai versi attempt berubah sejak dibaca.
var errVersionConflict = errors.New("versi attempt berubah")

// maxStateRetries membatasi pengulangan saat versi attempt bentrok.
const maxStateRetries = 5

// applyEvent membaca attempt, menerapkan event, lalu menyimpan hasilnya
// hanya bila versi attempt belum berubah. Bila berubah (misalnya pengawas
// menambah waktu di saat yang sama), event dihitung ulang dari data terbaru.
func (s *ExamService) applyEvent(ctx context.Context, id uuid.UUID, ev attempt.Event, opts attempt.Attempt) (Attempt, error) {
	for i := 0; i < maxStateRetries; i++ {
		att, err := s.tryApplyEvent(ctx, id, ev, opts)
		if !errors.Is(err, errVersionConflict) {
			return att, err
		}
	}
	return Attempt{}, ErrAttemptBusy
}

func (s *ExamService) tryApplyEvent(ctx context.Context, id uuid.UUID, ev attempt.Event, opts attempt.Attempt) (Attempt, error) {
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		return Attempt{}, err
	}
	state := attempt.Attempt{
		Status:        cur.Status,
		MinSubmit:     opts.MinSubmit,
		Duration:      opts.Duration,
		AutoBlock:     opts.AutoBlock,
		MaxCounterOut: opts.MaxCounterOut,
		BlurCount:     int(cur.BlurCount),
		Blocked:       cur.Blocked,
		CurrentPart:   int(cur.CurrentPart),
		PausedTotal:   cur.PausedTotal,
	}
	if ev == attempt.EventPartDone {
		n, cerr := s.q.CountScheduleParts(ctx, cur.ScheduleID)
		if cerr != nil {
			return Attempt{}, cerr
		}
		state.PartCount = int(n)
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
	if err := s.commitState(ctx, cur, next, ev); err != nil {
		return Attempt{}, err
	}
	s.changed(id)
	if got, gerr := s.GetAttempt(ctx, id); gerr == nil {
		return got, nil
	}
	// Status sudah tersimpan; jangan laporkan gagal hanya karena baca ulang gagal.
	return withState(cur, next), nil
}

// commitState menyimpan state baru dan event-nya dalam satu transaksi. Saat
// attempt diserahkan, jawaban di Redis dikunci sebelum commit; bila commit
// gagal, kunci dilepas lagi sehingga attempt tetap bisa dikerjakan dan
// diserahkan ulang.
func (s *ExamService) commitState(ctx context.Context, cur Attempt, next attempt.Attempt, ev attempt.Event) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	n, err := q.UpdateAttemptState(ctx, stateParams(cur.ID, cur.Version, next))
	if err != nil {
		return err
	}
	if n == 0 {
		return errVersionConflict
	}
	if err := q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
		AttemptID: cur.ID,
		Kind:      string(ev),
		Payload:   []byte("{}"),
	}); err != nil {
		return err
	}
	locked := false
	if next.Status == attempt.StatusSubmitted && cur.Status != attempt.StatusSubmitted {
		// Kunci jawaban agar kiriman yang masih di jalan ditolak secara
		// atomik; penilaian sesudah ini membaca keadaan final.
		if err := s.store.LockAnswers(ctx, cur.ID.String()); err != nil {
			return err
		}
		locked = true
	}
	if err := tx.Commit(ctx); err != nil {
		if locked {
			_ = s.store.UnlockAnswers(context.WithoutCancel(ctx), cur.ID.String())
		}
		return err
	}
	return nil
}

// withState menyalin state hasil event ke Attempt lama (cadangan bila baca
// ulang setelah commit gagal).
func withState(cur Attempt, st attempt.Attempt) Attempt {
	out := cur
	out.Status = st.Status
	out.CurrentPart = int32(st.CurrentPart) //nolint:gosec // part kecil
	out.BlurCount = int32(st.BlurCount)     //nolint:gosec // counter kecil
	out.Blocked = st.Blocked
	out.PausedTotal = st.PausedTotal
	out.StartedAt = optTime(st.StartedAt)
	out.DeadlineAt = optTime(st.DeadlineAt)
	out.PausedAt = optTime(st.PausedAt)
	out.SubmittedAt = optTime(st.SubmittedAt)
	out.Version = cur.Version + 1
	return out
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func stateParams(id uuid.UUID, version int64, st attempt.Attempt) gen.UpdateAttemptStateParams {
	return gen.UpdateAttemptStateParams{
		ID:              id,
		Status:          string(st.Status),
		CurrentPart:     int32(st.CurrentPart), //nolint:gosec // part kecil
		StartedAt:       tsPtr(st.StartedAt),
		DeadlineAt:      tsPtr(st.DeadlineAt),
		PausedTotalMs:   st.PausedTotal.Milliseconds(),
		PausedAt:        tsPtr(st.PausedAt),
		SubmittedAt:     tsPtr(st.SubmittedAt),
		BlurCount:       int32(st.BlurCount), //nolint:gosec // counter kecil
		Blocked:         st.Blocked,
		ExpectedVersion: version,
	}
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

// FlushAnswers menulis entri autosave ke Postgres (dipakai worker). Hasilnya
// sejajar dengan entries: nil berarti entri selesai (tersimpan atau sengaja
// dibuang) dan boleh di-ack; selain nil berarti entri harus dicoba lagi.
//
// Entri yang dibuat sebelum attempt dimulai (misalnya sisa antrean sebelum
// pengawas mereset attempt) dibuang agar jawaban lama tidak hidup kembali.
// Entri milik attempt yang sudah dihapus juga dibuang.
func (s *ExamService) FlushAnswers(ctx context.Context, entries []exam.AutosaveEntry) []error {
	type attemptInfo struct {
		started *time.Time
		err     error
	}
	infos := make(map[uuid.UUID]attemptInfo)
	errs := make([]error, len(entries))
	for i, e := range entries {
		attemptID, err := uuid.Parse(e.AttemptID)
		if err != nil {
			continue
		}
		info, seen := infos[attemptID]
		if !seen {
			att, gerr := s.GetAttempt(ctx, attemptID)
			switch {
			case gerr == nil:
				info.started = att.StartedAt
			case errors.Is(gerr, pgx.ErrNoRows):
				// Attempt sudah dihapus: entri dibuang.
			default:
				info.err = gerr
			}
			infos[attemptID] = info
		}
		if info.err != nil {
			errs[i] = info.err
			continue
		}
		if info.started == nil || e.At.Before(*info.started) {
			continue
		}
		questionID, err := uuid.Parse(e.QuestionID)
		if err != nil {
			continue
		}
		errs[i] = s.q.UpsertAnswer(ctx, gen.UpsertAnswerParams{
			AttemptID:  attemptID,
			QuestionID: questionID,
			PartIndex:  int32(e.PartIndex), //nolint:gosec // part kecil
			Answer:     e.Answer,
			IsDoubtful: e.Doubtful,
			Version:    e.Version,
			At:         e.At,
		})
	}
	return errs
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

// LoginCandidate adalah peserta yang ditemukan tetapi passwordnya belum
// diperiksa.
type LoginCandidate struct {
	ExamParticipant
	hash string
}

// FindParticipant mencari peserta menurut nomor ujian. Tidak menghitung hash,
// jadi nomor yang salah bisa ditolak tanpa ikut antrean login.
func (s *ExamService) FindParticipant(ctx context.Context, examNo string) (LoginCandidate, error) {
	no := NormalizeExamNo(examNo)
	row, err := s.q.GetStudentByExamNo(ctx, no)
	if errors.Is(err, pgx.ErrNoRows) {
		// Nomor lama yang tersimpan dengan huruf kecil.
		if same, lerr := s.q.ListStudentIDsByExamNo(ctx, []string{no}); lerr == nil && len(same) == 1 {
			row, err = s.q.GetStudentByExamNo(ctx, same[0].ExamNo)
		}
	}
	if err != nil {
		return LoginCandidate{}, ErrLoginFailed
	}
	return LoginCandidate{
		ExamParticipant: ExamParticipant{ID: row.ID, ExamNo: row.ExamNo, Name: row.Name, IsActive: row.IsActive},
		hash:            row.PasswordHash,
	}, nil
}

// Verify memeriksa password peserta (argon2id, berat di CPU).
func (c LoginCandidate) Verify(password string) (ExamParticipant, error) {
	ok, err := auth.VerifyPassword(password, c.hash)
	if err != nil || !ok {
		return ExamParticipant{}, ErrLoginFailed
	}
	if !c.IsActive {
		return ExamParticipant{}, ErrInactive
	}
	return c.ExamParticipant, nil
}

// LoginParticipant memverifikasi nomor ujian dan password peserta.
func (s *ExamService) LoginParticipant(ctx context.Context, examNo, password string) (ExamParticipant, error) {
	c, err := s.FindParticipant(ctx, examNo)
	if err != nil {
		return ExamParticipant{}, err
	}
	return c.Verify(password)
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
	// Ulang otomatis bila nilai di bawah KKM.
	RetakeEnabled bool
	KKM           float64
	MaxRetakes    int32
	AIGrading     bool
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
			RetakeEnabled:   r.RetakeEnabled,
			KKM:             numericFloat(r.Kkm),
			MaxRetakes:      r.MaxRetakes,
			AIGrading:       r.AiGrading,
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
	// Ulang otomatis bila nilai di bawah KKM (docs/spec/ulang-otomatis.md).
	RetakeEnabled bool
	KKM           float64
	MaxRetakes    int32
	// AIGrading: jawaban uraian jadwal dinilai Koreksi AI.
	AIGrading bool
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
		RetakeEnabled: row.RetakeEnabled,
		KKM:           numericFloat(row.Kkm),
		MaxRetakes:    row.MaxRetakes,
		AIGrading:     row.AiGrading,
	}, nil
}

// ScheduleView adalah setelan jadwal untuk ditampilkan ke siswa.
type ScheduleView struct {
	ScheduleConfig
	Retake bool // hasil RetakeApplies
}

// RecentScheduleView mengambil setelan jadwal yang boleh setua recentTTL.
// Hanya untuk tampilan; pemeriksaan aturan memakai GetScheduleConfig.
func (s *ExamService) RecentScheduleView(ctx context.Context, scheduleID uuid.UUID) (ScheduleView, error) {
	return s.recent.load(scheduleID, func() (ScheduleView, error) {
		cfg, err := s.GetScheduleConfig(ctx, scheduleID)
		if err != nil {
			return ScheduleView{}, err
		}
		retake, err := s.RetakeApplies(ctx, cfg)
		return ScheduleView{ScheduleConfig: cfg, Retake: retake}, err
	})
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
		s.keys.drop(id)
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
	res, _, err := s.grade(ctx, attemptID)
	return res.Score, res.NeedsManual, err
}

// grade seperti Grade, ditambah jawaban yang dinilai.
func (s *ExamService) grade(ctx context.Context, attemptID uuid.UUID) (GradeResult, map[uuid.UUID]json.RawMessage, error) {
	res, answers, err := s.evaluateAttempt(ctx, attemptID)
	if err != nil || res.NeedsManual {
		return res, answers, err
	}
	n, err := s.q.SetAttemptScore(ctx, gen.SetAttemptScoreParams{
		ID:    attemptID,
		Score: numericFromFloat(res.Score),
	})
	if err != nil {
		return GradeResult{}, nil, err
	}
	if n == 0 {
		// Attempt di-reset atau belum dikumpulkan saat dinilai.
		return GradeResult{}, nil, ErrNotSubmitted
	}
	s.changed(attemptID)
	return res, answers, nil
}

// ErrNotSubmitted dikembalikan Grade bila attempt tidak berstatus dikumpulkan.
var ErrNotSubmitted = errors.New("attempt belum dikumpulkan")

// eventGradeManual menandai attempt yang menunggu koreksi esai, supaya
// worker tidak menilainya ulang terus-menerus.
const eventGradeManual = "grade_manual"

// ListUngradedSubmitted mengambil attempt yang sudah dikumpulkan tapi belum
// bernilai dan belum ditandai menunggu koreksi esai.
func (s *ExamService) ListUngradedSubmitted(ctx context.Context, limit int32) ([]uuid.UUID, error) {
	return s.q.ListUngradedSubmitted(ctx, limit)
}

// MarkManualGrading mencatat bahwa attempt menunggu koreksi esai.
func (s *ExamService) MarkManualGrading(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
		AttemptID: attemptID,
		Kind:      eventGradeManual,
		Payload:   []byte("{}"),
	})
}

// Evaluate menilai attempt tanpa menyimpan: nilai akhir, nilai per part, dan
// skor tiap soal (dipakai Grade dan detail hasil).
func (s *ExamService) Evaluate(ctx context.Context, attemptID uuid.UUID) (GradeResult, error) {
	res, _, err := s.evaluateAttempt(ctx, attemptID)
	return res, err
}

func (s *ExamService) evaluateAttempt(ctx context.Context, attemptID uuid.UUID) (GradeResult, map[uuid.UUID]json.RawMessage, error) {
	att, err := s.GetAttempt(ctx, attemptID)
	if err != nil {
		return GradeResult{}, nil, err
	}
	answers, err := s.ListAnswers(ctx, attemptID)
	if err != nil {
		return GradeResult{}, nil, err
	}
	ansMap := make(map[uuid.UUID]json.RawMessage, len(answers))
	for _, a := range answers {
		ansMap[a.QuestionID] = a.Answer
	}
	// Nilai koreksi manual (skala 0-100), ambil yang terbaru per soal.
	reviewRows, err := s.q.ListEssayReviews(ctx, attemptID)
	if err != nil {
		return GradeResult{}, nil, err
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
	res, err := s.evaluate(ctx, att.ScheduleID, att.SubmittedAt, ansMap, reviews)
	return res, ansMap, err
}

// evaluate menilai satu set jawaban dengan kunci terbaru. Dipakai untuk
// percobaan berjalan dan percobaan lama di attempt_tries.
func (s *ExamService) evaluate(ctx context.Context, scheduleID uuid.UUID, submittedAt *time.Time, answers map[uuid.UUID]json.RawMessage, reviews map[uuid.UUID]float64) (GradeResult, error) {
	key, err := s.keys.load(scheduleID, func() (gradeKey, error) { return s.loadGradeKey(ctx, scheduleID) })
	if err != nil {
		return GradeResult{}, err
	}
	return ScoreAttempt(key.at(submittedAt), answers, reviews), nil
}

// loadGradeKey menyusun soal dan kunci jawaban terbaru satu jadwal; soal tanpa
// kunci di DB tetap menjadi penyebut (nilai 0) agar soal yang hilang tidak
// menaikkan nilai.
func (s *ExamService) loadGradeKey(ctx context.Context, scheduleID uuid.UUID) (gradeKey, error) {
	paket, err := s.GetPaket(ctx, scheduleID, DefaultPaketTTL)
	if err != nil {
		return gradeKey{}, err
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
	questions := map[uuid.UUID]gen.ListQuestionsForEvaluateRow{}
	if len(ids) > 0 {
		rows, qerr := s.q.ListQuestionsForEvaluate(ctx, ids)
		if qerr != nil {
			return gradeKey{}, qerr
		}
		for _, r := range rows {
			questions[r.ID] = r
		}
	}
	key := gradeKey{parts: make([]GradePart, 0, len(paket.Parts))}
	for _, p := range paket.Parts {
		gp := GradePart{Weight: p.Weight}
		for _, pq := range p.Questions {
			id, perr := uuid.Parse(pq.ID)
			if perr != nil {
				continue
			}
			gq := GradeQuestion{ID: id, Question: question.Question{Type: question.Type(pq.Type)}}
			if row, ok := questions[id]; ok {
				gq.CreatedAt = row.CreatedAt
				if row.CreatedAt.After(key.newest) {
					key.newest = row.CreatedAt
				}
				// Payload tidak diperlukan untuk penilaian, jadi kunci
				// jawaban di-unmarshal langsung tanpa validasi payload;
				// hanya kolom matriks yang dipakai (nilai per baris).
				q := &gq.Question
				q.Type = question.Type(row.QuestionType)
				q.AbsoluteEval = row.AbsoluteEval
				q.CaseSensitive = row.CaseSensitive
				if len(row.AnswerKey) > 0 {
					_ = json.Unmarshal(row.AnswerKey, &q.AnswerKey)
				}
				if len(row.Columns) > 0 {
					_ = json.Unmarshal(row.Columns, &q.Payload.Columns)
				}
			}
			gp.Questions = append(gp.Questions, gq)
		}
		key.parts = append(key.parts, gp)
	}
	return key, nil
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
