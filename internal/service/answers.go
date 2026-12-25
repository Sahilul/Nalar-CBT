package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
	"nalar/internal/domain/question"
	"nalar/internal/exam"
)

// Error penyimpanan jawaban.
var (
	// ErrNotEnrolled dikembalikan bila peserta tidak terdaftar di jadwal.
	ErrNotEnrolled = errors.New("peserta tidak terdaftar di jadwal ini")
	// ErrAnswerClosed dikembalikan bila attempt tidak sedang dikerjakan
	// (sudah selesai, dijeda, diblokir, transisi, atau waktu habis).
	ErrAnswerClosed = errors.New("ujian tidak sedang berlangsung")
	// ErrQuestionNotInPart dikembalikan bila soal bukan bagian part aktif.
	ErrQuestionNotInPart = errors.New("soal bukan bagian dari sesi yang sedang dikerjakan")
	// ErrStaleAnswer dikembalikan bila kiriman lebih lama dari yang tersimpan.
	ErrStaleAnswer = exam.ErrStaleAnswer
	// ErrStaleTry dikembalikan bila jawaban dibuat pada percobaan lain
	// (antrean perangkat dari sebelum mengulang).
	ErrStaleTry = errors.New("jawaban dari percobaan lain")
)

// DefaultPaketTTL adalah masa simpan paket soal di Redis.
const DefaultPaketTTL = 6 * time.Hour

// IsEnrolled melaporkan apakah peserta anggota salah satu group target jadwal
// atau ujiannya di jadwal itu masih berjalan.
func (s *ExamService) IsEnrolled(ctx context.Context, scheduleID, studentID uuid.UUID) (bool, error) {
	return s.q.IsStudentEnrolled(ctx, gen.IsStudentEnrolledParams{ScheduleID: scheduleID, StudentID: studentID})
}

// paketIndex memetakan soal ke part pada satu paket.
type paketIndex struct {
	at     time.Time
	partOf map[uuid.UUID]int
}

// paketIndexTTL membatasi umur indeks lokal; paket yang diubah admin akan
// terbaca ulang paling lambat setelah durasi ini.
const paketIndexTTL = time.Minute

type paketIndexCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]paketIndex
}

func (c *paketIndexCache) get(id uuid.UUID) (paketIndex, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[id]
	if !ok || time.Since(v.at) > paketIndexTTL {
		return paketIndex{}, false
	}
	return v, true
}

func (c *paketIndexCache) put(id uuid.UUID, v paketIndex) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = make(map[uuid.UUID]paketIndex)
	}
	c.m[id] = v
}

func (c *paketIndexCache) drop(ids ...uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		delete(c.m, id)
	}
}

// partOfQuestion mengembalikan indeks part soal pada paket jadwal.
func (s *ExamService) partOfQuestion(ctx context.Context, scheduleID, questionID uuid.UUID) (int, bool, error) {
	idx, ok := s.pidx.get(scheduleID)
	if !ok {
		paket, err := s.GetPaket(ctx, scheduleID, DefaultPaketTTL)
		if err != nil {
			return 0, false, err
		}
		idx = paketIndex{at: time.Now(), partOf: make(map[uuid.UUID]int)}
		for _, p := range paket.Parts {
			for _, q := range p.Questions {
				if id, perr := uuid.Parse(q.ID); perr == nil {
					idx.partOf[id] = p.Index
				}
			}
		}
		s.pidx.put(scheduleID, idx)
	}
	part, found := idx.partOf[questionID]
	return part, found, nil
}

// AnswerInput adalah jawaban yang dikirim peserta.
type AnswerInput struct {
	AttemptID  uuid.UUID
	QuestionID uuid.UUID
	Answer     json.RawMessage
	Doubtful   bool
	// ClientSeq adalah nomor urut kiriman dari klien (hanya untuk menolak
	// kiriman yang tertukar urutan; bukan versi yang disimpan).
	ClientSeq int64
	// TryNo adalah percobaan tempat jawaban dibuat (0 dianggap 1).
	TryNo int32
}

// SaveAnswerChecked memvalidasi lalu menyimpan jawaban peserta:
//   - attempt harus in_progress dan belum lewat deadline;
//   - soal harus bagian dari part yang sedang dikerjakan (part ditentukan
//     server dari paket, bukan dari klien);
//   - bentuk dan ukuran jawaban harus valid.
//
// Mengembalikan versi jawaban yang ditetapkan server.
func (s *ExamService) SaveAnswerChecked(ctx context.Context, in AnswerInput) (int64, error) {
	att, err := s.GetAttempt(ctx, in.AttemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAttemptNotFound
	}
	if err != nil {
		return 0, err
	}
	if want := max(in.TryNo, 1); att.TryNo > 0 && want != att.TryNo {
		return 0, ErrStaleTry
	}
	if att.Status != attempt.StatusInProgress {
		return 0, ErrAnswerClosed
	}
	if att.DeadlineAt != nil && att.PausedAt == nil && !time.Now().Before(*att.DeadlineAt) {
		return 0, ErrAnswerClosed
	}
	part, found, err := s.partOfQuestion(ctx, att.ScheduleID, in.QuestionID)
	if err != nil {
		return 0, err
	}
	if !found || int32(part) != att.CurrentPart { //nolint:gosec // part kecil
		return 0, ErrQuestionNotInPart
	}
	if _, err := question.DecodeAnswer(in.Answer); err != nil {
		return 0, err
	}
	ans := in.Answer
	if len(ans) == 0 {
		ans = json.RawMessage("null")
	}
	v, err := s.store.SaveAnswer(ctx, exam.AutosaveEntry{
		AttemptID:  in.AttemptID.String(),
		QuestionID: in.QuestionID.String(),
		PartIndex:  part,
		Answer:     ans,
		Doubtful:   in.Doubtful,
		Version:    in.ClientSeq,
		At:         time.Now(),
	})
	if errors.Is(err, exam.ErrAnswersLocked) {
		return 0, ErrAnswerClosed
	}
	return v, err
}

// ResetAnswerSeq menghapus nomor urut klien per soal (lihat
// exam.Store.ResetClientSeq). Dipanggil saat peserta melanjutkan attempt.
func (s *ExamService) ResetAnswerSeq(ctx context.Context, attemptID uuid.UUID) error {
	return s.store.ResetClientSeq(ctx, attemptID.String())
}

// ClearAnswerCache menghapus cache dan kunci jawaban attempt (setelah reset).
func (s *ExamService) ClearAnswerCache(ctx context.Context, attemptID uuid.UUID) error {
	return s.store.ClearAnswers(ctx, attemptID.String())
}

// mergeCachedAnswers menimpa jawaban Postgres dengan cache Redis (cache
// selalu paling baru karena worker autosave menulis ke Postgres belakangan).
func mergeCachedAnswers(db []Answer, cached map[string]exam.AutosaveEntry) []Answer {
	if len(cached) == 0 {
		return db
	}
	byID := make(map[uuid.UUID]Answer, len(db)+len(cached))
	for _, a := range db {
		byID[a.QuestionID] = a
	}
	for qid, e := range cached {
		id, err := uuid.Parse(qid)
		if err != nil {
			continue
		}
		byID[id] = Answer{
			QuestionID: id,
			PartIndex:  int32(e.PartIndex), //nolint:gosec // part kecil
			Answer:     e.Answer,
			Doubtful:   e.Doubtful,
			Version:    e.Version,
		}
	}
	out := make([]Answer, 0, len(byID))
	for _, a := range byID {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].QuestionID.String() < out[j].QuestionID.String() })
	return out
}
