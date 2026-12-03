package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
)

// ErrBankNotFound dikembalikan bila bank soal tidak ada.
var ErrBankNotFound = errors.New("bank soal tidak ditemukan")

// ItemStatistic adalah statistik satu butir soal.
type ItemStatistic struct {
	QuestionID     uuid.UUID       `json:"question_id"`
	Sequence       int32           `json:"sequence"`
	QuestionType   int16           `json:"question_type"`
	SampleSize     int32           `json:"sample_size"`
	CorrectCount   int32           `json:"correct_count"`
	PValue         float64         `json:"p_value"`
	Discrimination float64         `json:"discrimination"`
	Distractors    map[string]int  `json:"distractors"`
	GeneratedAt    string          `json:"generated_at"`
	Payload        json.RawMessage `json:"payload"`
	AnswerKey      json.RawMessage `json:"answer_key"`
}

// BankStatistic adalah ringkasan statistik satu bank soal.
type BankStatistic struct {
	BankID      uuid.UUID `json:"bank_id"`
	SampleSize  int32     `json:"sample_size"`
	Mean        float64   `json:"mean"`
	StdDev      float64   `json:"std_dev"`
	MinScore    float64   `json:"min_score"`
	MaxScore    float64   `json:"max_score"`
	Reliability float64   `json:"reliability"`
	// ReliabilityMethod adalah rumus reliabilitas: "KR-20" atau
	// "Cronbach alpha"; kosong untuk angka lama yang perlu dihitung ulang.
	ReliabilityMethod string `json:"reliability_method"`
	GeneratedAt       string `json:"generated_at"`
	// Generated adalah GeneratedAt sebagai waktu (untuk hitung hasil baru).
	Generated time.Time `json:"-"`
}

// BankSummaryRow adalah baris daftar bank untuk halaman summary.
type BankSummaryRow struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	SubjectName   string     `json:"subject_name"`
	AuthorName    string     `json:"author_name"`
	QuestionCount int64      `json:"question_count"`
	ResultCount   int64      `json:"result_count"`
	GeneratedAt   *time.Time `json:"generated_at"`
}

// StatisticService menghitung statistik butir dan bank.
type StatisticService struct {
	q *gen.Queries
}

// NewStatisticService membuat service statistik.
func NewStatisticService(q *gen.Queries) *StatisticService {
	return &StatisticService{q: q}
}

// ListBanks mengembalikan bank soal untuk halaman summary.
// authorID nil berarti semua bank (khusus admin).
func (s *StatisticService) ListBanks(ctx context.Context, authorID *uuid.UUID) ([]BankSummaryRow, error) {
	var arg pgtype.UUID
	if authorID != nil {
		arg = pgtype.UUID{Bytes: *authorID, Valid: true}
	}
	rows, err := s.q.ListBanksForSummary(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]BankSummaryRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, BankSummaryRow{
			ID:            r.ID,
			Code:          r.Code,
			Name:          r.Name,
			SubjectName:   r.SubjectName,
			AuthorName:    r.AuthorName,
			QuestionCount: r.QuestionCount,
			ResultCount:   r.ResultCount,
			GeneratedAt:   timePtr(r.GeneratedAt),
		})
	}
	return out, nil
}

// statKey adalah pasangan attempt dan soal.
type statKey struct{ attempt, question uuid.UUID }

// statAttempt adalah satu attempt dalam populasi analisis.
type statAttempt struct {
	id        uuid.UUID
	score     float64
	hasScore  bool
	submitted *time.Time
}

// Generate menghitung dan menyimpan statistik butir serta bank.
//
// Populasi tiap butir adalah semua attempt yang sudah dinilai di jadwal yang
// memakai bank, kecuali attempt yang dikumpulkan sebelum soal itu dibuat.
// Soal yang tidak dijawab dihitung salah, sama dengan penilaian.
func (s *StatisticService) Generate(ctx context.Context, bankID uuid.UUID) (BankStatistic, error) {
	questions, err := s.q.ListBankQuestionsForStats(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}
	if len(questions) == 0 {
		return BankStatistic{}, ErrBankNotFound
	}
	attRows, err := s.q.ListBankGradedAttempts(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}
	answerRows, err := s.q.ListBankAnswersForStats(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}
	reviewRows, err := s.q.ListBankReviewsForStats(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}

	attempts := make([]statAttempt, 0, len(attRows))
	for _, r := range attRows {
		a := statAttempt{id: r.ID, submitted: tsToPtr(r.SubmittedAt)}
		if f, ferr := r.Score.Float64Value(); ferr == nil && f.Valid {
			a.score, a.hasScore = f.Float64, true
		}
		attempts = append(attempts, a)
	}
	answers := make(map[statKey][]byte, len(answerRows))
	for _, r := range answerRows {
		answers[statKey{r.AttemptID, r.QuestionID}] = r.Answer
	}
	reviews := make(map[statKey]float64, len(reviewRows))
	for _, r := range reviewRows {
		if f, ferr := r.Score.Float64Value(); ferr == nil && f.Valid {
			reviews[statKey{r.AttemptID, r.QuestionID}] = f.Float64
		}
	}

	// Urutkan attempt berdasarkan nilai untuk daya beda (kelompok atas/bawah 27%).
	ranked := make([]statAttempt, len(attempts))
	copy(ranked, attempts)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	groupSize := int(math.Max(1, math.Round(float64(len(ranked))*0.27)))
	upper := map[uuid.UUID]bool{}
	lower := map[uuid.UUID]bool{}
	for i, a := range ranked {
		if i < groupSize {
			upper[a.id] = true
		} else if i >= len(ranked)-groupSize {
			lower[a.id] = true
		}
	}

	// matrix: skor mentah butir per attempt, hanya butir yang dikerjakan
	// seluruh populasi (untuk reliabilitas).
	matrix := make([][]float64, len(attempts))
	for _, qr := range questions {
		q := statQuestion(qr)
		var sample, correct int32
		var hitSum, upperHit, lowerHit float64
		var upperTotal, lowerTotal int
		distractors := map[string]int{}
		all := true
		col := make([]float64, len(attempts))
		for i, a := range attempts {
			if a.submitted != nil && qr.CreatedAt.After(*a.submitted) {
				all = false
				continue
			}
			k := statKey{a.id, qr.ID}
			raw := answers[k]
			distractors[answerSignature(raw)]++
			rv, reviewed := reviews[k]
			hit, score := itemScore(q, raw, rv, reviewed)
			col[i] = score
			sample++
			hitSum += hit
			if hit >= 1 {
				correct++
			}
			if upper[a.id] {
				upperTotal++
				upperHit += hit
			}
			if lower[a.id] {
				lowerTotal++
				lowerHit += hit
			}
		}
		if all {
			for i := range attempts {
				matrix[i] = append(matrix[i], col[i])
			}
		}
		var pValue, disc float64
		if sample > 0 {
			pValue = hitSum / float64(sample)
		}
		if upperTotal > 0 && lowerTotal > 0 {
			disc = upperHit/float64(upperTotal) - lowerHit/float64(lowerTotal)
		}
		raw, _ := json.Marshal(distractors)
		if err := s.q.UpsertItemStatistic(ctx, gen.UpsertItemStatisticParams{
			QuestionID:     qr.ID,
			BankID:         bankID,
			SampleSize:     sample,
			CorrectCount:   correct,
			PValue:         numericFromFloat(pValue),
			Discrimination: numericFromFloat(disc),
			Distractors:    raw,
		}); err != nil {
			return BankStatistic{}, err
		}
	}

	// Statistik bank dari nilai attempt (skala 0-100).
	scores := make([]float64, 0, len(attempts))
	for _, a := range attempts {
		if a.hasScore {
			scores = append(scores, a.score)
		}
	}
	stat := BankStatistic{BankID: bankID, SampleSize: ClampInt32(len(scores))}
	if len(scores) > 0 {
		var sum float64
		minS, maxS := scores[0], scores[0]
		for _, v := range scores {
			sum += v
			minS = math.Min(minS, v)
			maxS = math.Max(maxS, v)
		}
		stat.Mean = sum / float64(len(scores))
		stat.StdDev = math.Sqrt(popVariance(scores))
		stat.MinScore = minS
		stat.MaxScore = maxS
	}
	stat.Reliability, stat.ReliabilityMethod = reliability(matrix)
	if err := s.q.UpsertBankStatistic(ctx, gen.UpsertBankStatisticParams{
		BankID:            bankID,
		SampleSize:        stat.SampleSize,
		Mean:              numericFromFloat(stat.Mean),
		StdDev:            numericFromFloat(stat.StdDev),
		MinScore:          numericFromFloat(stat.MinScore),
		MaxScore:          numericFromFloat(stat.MaxScore),
		Reliability:       numericFromFloat(stat.Reliability),
		ReliabilityMethod: stat.ReliabilityMethod,
	}); err != nil {
		return BankStatistic{}, err
	}
	return stat, nil
}

// Rumus reliabilitas yang dipakai (BankStatistic.ReliabilityMethod).
const (
	ReliabilityKR20  = "KR-20"
	ReliabilityAlpha = "Cronbach alpha"
)

// reliability menghitung reliabilitas dari skor mentah butir (baris =
// peserta, kolom = butir, skala 0-1). Bila semua skor 0 atau 1 rumusnya
// KR-20, selain itu Cronbach alpha; keduanya k/(k-1) × (1 - Σvar butir /
// var total) dengan ragam populasi. Hasil di bawah 0 ditulis 0.
func reliability(matrix [][]float64) (float64, string) {
	method := ReliabilityKR20
	n := len(matrix)
	if n == 0 {
		return 0, method
	}
	k := len(matrix[0])
	totals := make([]float64, n)
	var itemVar float64
	col := make([]float64, n)
	for j := 0; j < k; j++ {
		for i := 0; i < n; i++ {
			v := matrix[i][j]
			if v != 0 && v != 1 {
				method = ReliabilityAlpha
			}
			col[i] = v
			totals[i] += v
		}
		itemVar += popVariance(col)
	}
	if k < 2 || n < 2 {
		return 0, method
	}
	totalVar := popVariance(totals)
	if totalVar <= 0 {
		return 0, method
	}
	r := float64(k) / float64(k-1) * (1 - itemVar/totalVar)
	if r < 0 || math.IsNaN(r) {
		r = 0
	}
	return math.Min(r, 1), method
}

// popVariance menghitung ragam (variance) populasi (dibagi n).
func popVariance(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var mean float64
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	var sum float64
	for _, x := range v {
		sum += (x - mean) * (x - mean)
	}
	return sum / float64(len(v))
}

// Items mengembalikan statistik butir satu bank.
func (s *StatisticService) Items(ctx context.Context, bankID uuid.UUID) ([]ItemStatistic, error) {
	rows, err := s.q.ListItemStatistics(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make([]ItemStatistic, 0, len(rows))
	for _, r := range rows {
		var p, d float64
		if f, ferr := r.PValue.Float64Value(); ferr == nil && f.Valid {
			p = f.Float64
		}
		if f, ferr := r.Discrimination.Float64Value(); ferr == nil && f.Valid {
			d = f.Float64
		}
		dist := map[string]int{}
		if len(r.Distractors) > 0 {
			_ = json.Unmarshal(r.Distractors, &dist)
		}
		out = append(out, ItemStatistic{
			QuestionID:     r.QuestionID,
			Sequence:       r.Sequence,
			QuestionType:   r.QuestionType,
			SampleSize:     r.SampleSize,
			CorrectCount:   r.CorrectCount,
			PValue:         p,
			Discrimination: d,
			Distractors:    dist,
			GeneratedAt:    r.GeneratedAt.Format("2006-01-02 15:04"),
			Payload:        json.RawMessage(r.Payload),
			AnswerKey:      json.RawMessage(r.AnswerKey),
		})
	}
	return out, nil
}

// Bank mengembalikan statistik ringkas satu bank.
func (s *StatisticService) Bank(ctx context.Context, bankID uuid.UUID) (BankStatistic, error) {
	row, err := s.q.GetBankStatistic(ctx, bankID)
	if err != nil {
		return BankStatistic{}, ErrBankNotFound
	}
	out := BankStatistic{
		BankID:            row.BankID,
		SampleSize:        row.SampleSize,
		ReliabilityMethod: row.ReliabilityMethod,
		GeneratedAt:       row.GeneratedAt.Format("2006-01-02 15:04"),
		Generated:         row.GeneratedAt,
	}
	if f, ferr := row.Mean.Float64Value(); ferr == nil && f.Valid {
		out.Mean = f.Float64
	}
	if f, ferr := row.StdDev.Float64Value(); ferr == nil && f.Valid {
		out.StdDev = f.Float64
	}
	if f, ferr := row.MinScore.Float64Value(); ferr == nil && f.Valid {
		out.MinScore = f.Float64
	}
	if f, ferr := row.MaxScore.Float64Value(); ferr == nil && f.Valid {
		out.MaxScore = f.Float64
	}
	if f, ferr := row.Reliability.Float64Value(); ferr == nil && f.Valid {
		out.Reliability = f.Float64
	}
	return out, nil
}

// answerSignature menghasilkan kunci ringkas untuk menghitung distraktor.
func answerSignature(raw []byte) string {
	if len(raw) == 0 {
		return "(kosong)"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "(tidak valid)"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "(tidak valid)"
	}
	s := string(b)
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// statQuestion menyusun soal untuk analisis seperti saat penilaian: kunci
// dan payload dibaca tanpa validasi, agar soal yang belum lengkap tetap
// dinilai sama dengan Evaluate.
func statQuestion(r gen.ListBankQuestionsForStatsRow) question.Question {
	q := question.Question{
		Type:          question.Type(r.QuestionType),
		AbsoluteEval:  r.AbsoluteEval,
		CaseSensitive: r.CaseSensitive,
	}
	if len(r.Payload) > 0 {
		_ = json.Unmarshal(r.Payload, &q.Payload)
	}
	if len(r.AnswerKey) > 0 {
		_ = json.Unmarshal(r.AnswerKey, &q.AnswerKey)
	}
	return q
}

// itemScore menilai satu jawaban untuk analisis. hit dipakai tingkat
// kesukaran dan daya beda (1 = benar penuh; uraian memakai nilai koreksi
// 0-1), score adalah skor mentah 0-1 seperti di penilaian (untuk reliabilitas).
// Jawaban kosong atau rusak bernilai 0.
func itemScore(q question.Question, raw []byte, review float64, reviewed bool) (hit, score float64) {
	ans, err := question.DecodeAnswer(raw)
	if err != nil {
		return 0, 0
	}
	if q.Type.IsManual() {
		if manualBlank(ans) || !reviewed {
			return 0, 0
		}
		v := math.Min(math.Max(review, 0), 100) / 100
		return v, v
	}
	res := question.Scorer{Point: 1}.Score(q, ans)
	if !res.Blank && res.Total > 0 && res.Correct == res.Total {
		hit = 1
	}
	return hit, res.Score
}

// isAnswerCorrect melaporkan jawaban soal otomatis yang benar penuh.
func isAnswerCorrect(q question.Question, raw []byte) bool {
	if q.Type.IsManual() {
		return false
	}
	hit, _ := itemScore(q, raw, 0, false)
	return hit >= 1
}

// BankSchedule adalah jadwal sumber data analisis satu bank.
type BankSchedule struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	EventName string    `json:"event_name"`
	Graded    int64     `json:"graded"`
}

// Schedules mengembalikan jadwal yang memakai bank dan sudah punya hasil.
func (s *StatisticService) Schedules(ctx context.Context, bankID uuid.UUID) ([]BankSchedule, error) {
	rows, err := s.q.ListBankSchedules(ctx, bankID)
	if err != nil {
		return nil, err
	}
	out := make([]BankSchedule, 0, len(rows))
	for _, r := range rows {
		out = append(out, BankSchedule{ID: r.ID, Name: r.Name, EventName: r.EventName, Graded: r.Graded})
	}
	return out, nil
}

// ResultsSince menghitung hasil ujian (attempt dinilai) yang memakai bank
// sesudah waktu tertentu; dipakai untuk "ada N hasil baru sejak dihitung".
func (s *StatisticService) ResultsSince(ctx context.Context, bankID uuid.UUID, since time.Time) (int64, error) {
	return s.q.CountBankResultsSince(ctx, gen.CountBankResultsSinceParams{
		BankID: bankID,
		Since:  since,
	})
}
