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
	GeneratedAt string    `json:"generated_at"`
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

// Generate menghitung dan menyimpan statistik butir serta bank.
func (s *StatisticService) Generate(ctx context.Context, bankID uuid.UUID) (BankStatistic, error) {
	questions, err := s.q.ListBankQuestionsForStats(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}
	if len(questions) == 0 {
		return BankStatistic{}, ErrBankNotFound
	}
	answers, err := s.q.ListBankAnswersForStats(ctx, bankID)
	if err != nil {
		return BankStatistic{}, err
	}

	// Kelompokkan jawaban per soal dan per attempt.
	perQuestion := map[uuid.UUID][]gen.ListBankAnswersForStatsRow{}
	attemptScore := map[uuid.UUID]float64{}
	for _, a := range answers {
		perQuestion[a.QuestionID] = append(perQuestion[a.QuestionID], a)
		if f, ferr := a.Score.Float64Value(); ferr == nil && f.Valid {
			attemptScore[a.AttemptID] = f.Float64
		}
	}

	// Urutkan attempt berdasarkan skor untuk daya beda (upper/lower 27%).
	attemptIDs := make([]uuid.UUID, 0, len(attemptScore))
	for id := range attemptScore {
		attemptIDs = append(attemptIDs, id)
	}
	sort.Slice(attemptIDs, func(i, j int) bool {
		return attemptScore[attemptIDs[i]] > attemptScore[attemptIDs[j]]
	})
	groupSize := int(math.Max(1, math.Round(float64(len(attemptIDs))*0.27)))
	upper := map[uuid.UUID]bool{}
	lower := map[uuid.UUID]bool{}
	for i, id := range attemptIDs {
		if i < groupSize {
			upper[id] = true
		} else if i >= len(attemptIDs)-groupSize {
			lower[id] = true
		}
	}

	for _, q := range questions {
		rows := perQuestion[q.ID]
		sample := ClampInt32(len(rows))
		var correct int32
		distractors := map[string]int{}
		var upperCorrect, lowerCorrect, upperTotal, lowerTotal int
		for _, r := range rows {
			key := answerSignature(r.Answer)
			distractors[key]++
			isCorrect := isAnswerCorrect(q, r.Answer)
			if isCorrect {
				correct++
			}
			if upper[r.AttemptID] {
				upperTotal++
				if isCorrect {
					upperCorrect++
				}
			}
			if lower[r.AttemptID] {
				lowerTotal++
				if isCorrect {
					lowerCorrect++
				}
			}
		}
		var pValue, disc float64
		if sample > 0 {
			pValue = float64(correct) / float64(sample)
		}
		if upperTotal > 0 && lowerTotal > 0 {
			disc = float64(upperCorrect)/float64(upperTotal) - float64(lowerCorrect)/float64(lowerTotal)
		}
		raw, _ := json.Marshal(distractors)
		if err := s.q.UpsertItemStatistic(ctx, gen.UpsertItemStatisticParams{
			QuestionID:     q.ID,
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

	// Statistik bank dari skor attempt.
	scores := make([]float64, 0, len(attemptScore))
	for _, v := range attemptScore {
		scores = append(scores, v)
	}
	stat := BankStatistic{BankID: bankID, SampleSize: ClampInt32(len(scores))}
	if len(scores) > 0 {
		var sum float64
		minS, maxS := scores[0], scores[0]
		for _, v := range scores {
			sum += v
			if v < minS {
				minS = v
			}
			if v > maxS {
				maxS = v
			}
		}
		mean := sum / float64(len(scores))
		var variance float64
		for _, v := range scores {
			variance += (v - mean) * (v - mean)
		}
		variance /= float64(len(scores))
		stat.Mean = mean
		stat.StdDev = math.Sqrt(variance)
		stat.MinScore = minS
		stat.MaxScore = maxS
		if stat.StdDev > 0 {
			// Estimasi reliabilitas sederhana (KR-21 dengan p rata-rata 0.5).
			stat.Reliability = 1 - (0.25*float64(len(questions)))/variance
			if stat.Reliability < 0 {
				stat.Reliability = 0
			}
		}
	}
	if err := s.q.UpsertBankStatistic(ctx, gen.UpsertBankStatisticParams{
		BankID:      bankID,
		SampleSize:  stat.SampleSize,
		Mean:        numericFromFloat(stat.Mean),
		StdDev:      numericFromFloat(stat.StdDev),
		MinScore:    numericFromFloat(stat.MinScore),
		MaxScore:    numericFromFloat(stat.MaxScore),
		Reliability: numericFromFloat(stat.Reliability),
	}); err != nil {
		return BankStatistic{}, err
	}
	return stat, nil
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
		BankID:      row.BankID,
		SampleSize:  row.SampleSize,
		GeneratedAt: row.GeneratedAt.Format("2006-01-02 15:04"),
		Generated:   row.GeneratedAt,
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

// isAnswerCorrect menilai satu jawaban terhadap kunci soal.
func isAnswerCorrect(q gen.ListBankQuestionsForStatsRow, raw []byte) bool {
	parsed, err := question.Parse(question.Type(q.QuestionType), q.Payload, q.AnswerKey)
	if err != nil {
		return false
	}
	var ans question.Answer
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &ans); err != nil {
			return false
		}
	}
	res := question.Scorer{Point: 1}.Score(parsed, ans)
	return !res.Manual && !res.Blank && res.Correct == res.Total && res.Total > 0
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
