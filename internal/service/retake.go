package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
)

// Ulang otomatis bila nilai di bawah KKM (docs/spec/ulang-otomatis.md).

// ErrRetakeNotAllowed dikembalikan bila attempt tidak boleh diulang:
// jadwal tanpa ulang otomatis, belum dinilai, sudah mencapai KKM,
// kesempatan habis, atau dihentikan admin.
var ErrRetakeNotAllowed = errors.New("percobaan ulang tidak diizinkan")

// ErrRetakeBlocked dikembalikan bila peserta terblokir; pengawas membuka
// blokir dulu.
var ErrRetakeBlocked = errors.New("peserta terblokir")

// eventRetake dicatat di attempt_events setiap kali percobaan ulang dimulai.
const eventRetake = "retake"

// RetakeFor menghitung keadaan ulang otomatis attempt. ok=false bila jadwal
// tanpa ulang otomatis atau attempt belum bernilai.
func RetakeFor(cfg ScheduleConfig, att Attempt) (attempt.Retake, bool) {
	if !cfg.RetakeEnabled || att.Status != attempt.StatusGraded || att.Score == nil {
		return attempt.Retake{}, false
	}
	return attempt.RetakeState(*att.Score, cfg.KKM, int(att.TryNo), int(cfg.MaxRetakes), att.RetakeStopped), true
}

// RetakeApplies melaporkan apakah ulang otomatis berlaku untuk jadwal.
// Jadwal yang memuat soal manual hanya berlaku bila memakai Koreksi AI:
// keputusan KKM baru diambil setelah attempt bernilai lengkap (graded), jadi
// tidak pernah memakai nilai sementara. Pemeriksaan ini berjaga kalau bank
// diubah setelah jadwal disimpan.
func (s *ExamService) RetakeApplies(ctx context.Context, cfg ScheduleConfig) (bool, error) {
	if !cfg.RetakeEnabled {
		return false, nil
	}
	if cfg.AIGrading {
		return true, nil
	}
	manual, err := s.ScheduleHasManual(ctx, cfg.ID)
	return !manual, err
}

// ScheduleHasManual melaporkan apakah paket jadwal memuat soal yang
// dikoreksi manual.
func (s *ExamService) ScheduleHasManual(ctx context.Context, scheduleID uuid.UUID) (bool, error) {
	paket, err := s.GetPaket(ctx, scheduleID, DefaultPaketTTL)
	if err != nil {
		return false, err
	}
	for _, p := range paket.Parts {
		for _, q := range p.Questions {
			for _, t := range essayTypes {
				if q.Type == t {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// triedAnswer adalah satu jawaban dalam salinan percobaan (attempt_tries.answers).
type triedAnswer struct {
	QuestionID uuid.UUID       `json:"question_id"`
	PartIndex  int32           `json:"part_index"`
	Answer     json.RawMessage `json:"answer"`
	Doubtful   bool            `json:"is_doubtful,omitempty"`
	// Review adalah nilai koreksi soal uraian percobaan ini (guru atau AI).
	Review *triedReview `json:"review,omitempty"`
}

// triedReview adalah salinan koreksi yang dipakai menilai percobaan.
type triedReview struct {
	Score  float64 `json:"score"`
	Source string  `json:"source"`
	Note   string  `json:"note,omitempty"`
	Flag   string  `json:"ai_flag,omitempty"`
	Model  string  `json:"ai_model,omitempty"`
}

// Retake memulai percobaan berikutnya dalam satu transaksi: percobaan yang
// selesai disalin ke riwayat, jawaban dan koreksinya dihapus, try_no naik,
// dan attempt langsung berjalan dengan tenggat penuh. Satu transaksi supaya
// tidak ada keadaan setengah jalan (sudah dikosongkan tetapi belum dimulai)
// yang membuat nilai peserta hilang dari Hasil.
func (s *ExamService) Retake(ctx context.Context, attemptID uuid.UUID, cfg ScheduleConfig) (Attempt, error) {
	err := s.WithAttemptLock(ctx, attemptID, func(ex *ExamService, q *gen.Queries) error {
		row, err := q.GetAttempt(ctx, attemptID)
		if err != nil {
			return err
		}
		att := attemptFromRow(row)
		st, ok := RetakeFor(cfg, att)
		if !ok || st.Status != attempt.RetakeCanRetake {
			return ErrRetakeNotAllowed
		}
		if att.Blocked {
			return ErrRetakeBlocked
		}
		answers, err := ex.ListAnswers(ctx, attemptID)
		if err != nil {
			return err
		}
		// Nilai percobaan ini sendiri; exam_attempts.score berisi nilai
		// tertinggi dari semua percobaan.
		res, err := ex.Evaluate(ctx, attemptID)
		if err != nil {
			return err
		}
		// Koreksi ikut disalin: guru lebih dulu, sama dengan yang dipakai Grade.
		reviewRows, err := q.ListEssayReviews(ctx, attemptID)
		if err != nil {
			return err
		}
		reviews := make(map[uuid.UUID]*triedReview, len(reviewRows))
		for _, r := range reviewRows {
			if _, seen := reviews[r.QuestionID]; seen {
				continue
			}
			tr := &triedReview{Source: r.Source, Note: r.Note, Flag: r.AiFlag, Model: r.AiModel}
			if f, ferr := r.Score.Float64Value(); ferr == nil && f.Valid {
				tr.Score = f.Float64
			}
			reviews[r.QuestionID] = tr
		}
		saved := make([]triedAnswer, 0, len(answers))
		for _, a := range answers {
			saved = append(saved, triedAnswer{QuestionID: a.QuestionID, PartIndex: a.PartIndex, Answer: a.Answer, Doubtful: a.Doubtful, Review: reviews[a.QuestionID]})
		}
		raw, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		if err := q.ArchiveAttemptTry(ctx, gen.ArchiveAttemptTryParams{
			AttemptID:   attemptID,
			TryNo:       att.TryNo,
			StartedAt:   row.StartedAt,
			SubmittedAt: row.SubmittedAt,
			Score:       numericFromFloat(res.Score),
			BlurCount:   att.BlurCount,
			Answers:     raw,
		}); err != nil {
			return err
		}
		n, err := q.PrepareRetake(ctx, gen.PrepareRetakeParams{ID: attemptID, ExpectedVersion: att.Version})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrAttemptBusy
		}
		if err := q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
			AttemptID: attemptID,
			Kind:      eventRetake,
			Payload:   []byte(fmt.Sprintf(`{"try_no":%d}`, att.TryNo+1)),
		}); err != nil {
			return err
		}
		// Mulai seperti /mulai (state machine yang sama); blur_count dibawa
		// (keputusan D).
		next, err := attempt.Apply(attempt.Attempt{
			Status:    attempt.StatusNotStarted,
			Duration:  time.Duration(cfg.DurationMin) * time.Minute,
			MinSubmit: time.Duration(cfg.MinSubmitMin) * time.Minute,
			BlurCount: int(att.BlurCount),
		}, attempt.EventStart, time.Now())
		if err != nil {
			return err
		}
		if n, err = q.UpdateAttemptState(ctx, stateParams(attemptID, att.Version+1, next)); err != nil {
			return err
		}
		if n == 0 {
			return ErrAttemptBusy
		}
		return q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
			AttemptID: attemptID,
			Kind:      string(attempt.EventStart),
			Payload:   []byte("{}"),
		})
	})
	if err != nil {
		return Attempt{}, err
	}
	s.changed(attemptID)
	// Kunci jawaban dari penyerahan sebelumnya dan cache jawaban lama harus
	// hilang, kalau tidak percobaan baru tidak bisa menyimpan jawaban.
	if err := s.store.ClearAnswers(ctx, attemptID.String()); err != nil {
		return Attempt{}, err
	}
	return s.GetAttempt(ctx, attemptID)
}

// eventTranslate dicatat saat halaman ujian terdeteksi diterjemahkan browser.
const eventTranslate = "translate"

// LogTranslate mencatat halaman ujian yang diterjemahkan browser.
func (s *ExamService) LogTranslate(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.InsertAttemptEvent(ctx, gen.InsertAttemptEventParams{
		AttemptID: attemptID,
		Kind:      eventTranslate,
		Payload:   []byte("{}"),
	})
}

// StopRetake menghentikan ulang otomatis satu attempt (Monitor).
func (s *ExamService) StopRetake(ctx context.Context, attemptID uuid.UUID) error {
	n, err := s.q.StopRetake(ctx, attemptID)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.changed(attemptID)
	return nil
}

// PendingRetake adalah jadwal yang masih harus diulang peserta.
type PendingRetake struct {
	AttemptID    uuid.UUID
	ScheduleID   uuid.UUID
	ScheduleName string
	Score        float64
	KKM          float64
	TryNo        int32
	TriesLeft    int // -1 = tanpa batas
}

// PendingRetakes mengembalikan jadwal yang masih harus diulang peserta dan
// masih bisa dikerjakan hari ini (tanggal ujian hari ini dan sesi peserta
// sedang dibuka). Kunci lepas sendiri bila salah satu syarat hilang
// (keputusan 6). Jeda pengawas diperiksa pemanggil.
func (s *ExamService) PendingRetakes(ctx context.Context, studentID uuid.UUID) ([]PendingRetake, error) {
	rows, err := s.q.ListStudentRetakeCandidates(ctx, studentID)
	if err != nil {
		return nil, err
	}
	today := Today()
	var out []PendingRetake
	for _, r := range rows {
		if !r.Score.Valid || !r.Kkm.Valid || r.Blocked {
			continue
		}
		if !r.ExamDate.Valid || !r.ExamDate.Time.Equal(today.Time) {
			continue
		}
		score, kkm := numericFloat(r.Score), numericFloat(r.Kkm)
		st := attempt.RetakeState(score, kkm, int(r.TryNo), int(r.MaxRetakes), false)
		if st.Status != attempt.RetakeCanRetake {
			continue
		}
		if !r.AiGrading {
			manual, err := s.ScheduleHasManual(ctx, r.ScheduleID)
			if err != nil {
				return nil, err
			}
			if manual {
				continue
			}
		}
		place, err := s.StudentPlacement(ctx, r.ScheduleID, studentID)
		if err != nil {
			return nil, err
		}
		if !place.CanStart() {
			continue
		}
		out = append(out, PendingRetake{
			AttemptID:    r.AttemptID,
			ScheduleID:   r.ScheduleID,
			ScheduleName: r.ScheduleName,
			Score:        score,
			KKM:          kkm,
			TryNo:        r.TryNo,
			TriesLeft:    st.TriesLeft,
		})
	}
	return out, nil
}

// AttemptTry adalah satu percobaan dalam riwayat attempt.
type AttemptTry struct {
	TryNo       int32      `json:"try_no"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	SubmittedAt *time.Time `json:"submitted_at,omitempty"`
	Score       *float64   `json:"score"`
	BlurCount   int32      `json:"blur_count"`
}

// ListTries mengembalikan riwayat percobaan attempt (tanpa percobaan berjalan).
func (s *ExamService) ListTries(ctx context.Context, attemptID uuid.UUID) ([]AttemptTry, error) {
	rows, err := s.q.ListAttemptTries(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	out := make([]AttemptTry, 0, len(rows))
	for _, r := range rows {
		t := AttemptTry{TryNo: r.TryNo, BlurCount: r.BlurCount, StartedAt: timePtr(r.StartedAt), SubmittedAt: timePtr(r.SubmittedAt)}
		if r.Score.Valid {
			v := numericFloat(r.Score)
			t.Score = &v
		}
		out = append(out, t)
	}
	return out, nil
}
