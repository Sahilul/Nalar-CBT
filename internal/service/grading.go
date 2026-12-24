package service

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"nalar/internal/domain/question"
)

// GradePart adalah satu part paket untuk penilaian.
type GradePart struct {
	// Weight adalah bobot part; <= 0 dianggap 1.
	Weight    float64
	Questions []GradeQuestion
}

// GradeQuestion adalah satu soal paket beserta kunci jawabannya.
type GradeQuestion struct {
	ID       uuid.UUID
	Question question.Question
	// CreatedAt nol bila soalnya sudah tidak ada di bank.
	CreatedAt time.Time
}

// gradeKey adalah soal dan kunci jawaban satu jadwal. Dipakai bersama banyak
// penilaian sekaligus, jadi isinya tidak boleh diubah.
type gradeKey struct {
	parts  []GradePart
	newest time.Time // waktu dibuat soal terbaru
}

// at mengembalikan soal yang sudah ada saat attempt dikumpulkan. Soal yang
// ditambahkan sesudahnya tidak pernah dilihat peserta, jadi tidak ikut
// dinilai (Nilai ulang).
func (k gradeKey) at(submittedAt *time.Time) []GradePart {
	if submittedAt == nil || !k.newest.After(*submittedAt) {
		return k.parts
	}
	out := make([]GradePart, len(k.parts))
	for i, p := range k.parts {
		out[i] = GradePart{Weight: p.Weight}
		for _, q := range p.Questions {
			if !q.CreatedAt.After(*submittedAt) {
				out[i].Questions = append(out[i].Questions, q)
			}
		}
	}
	return out
}

// GradeResult adalah hasil penilaian satu attempt.
type GradeResult struct {
	// Score adalah nilai akhir 0-100 (esai yang belum dikoreksi dihitung 0).
	Score float64
	// NeedsManual menandai ada esai terjawab yang belum dikoreksi.
	NeedsManual bool
	// Parts adalah nilai 0-100 tiap part sesuai urutan paket.
	Parts []float64
	// Items adalah skor 0-1 tiap soal; -1 untuk soal manual yang belum dikoreksi.
	Items map[uuid.UUID]float64
}

// ScoreAttempt menilai attempt terhadap seluruh soal paket.
//
// Aturan:
//   - penyebut tiap part adalah SEMUA soal part tersebut, bukan hanya yang
//     dijawab; soal kosong bernilai 0;
//   - jawaban untuk soal di luar paket diabaikan;
//   - soal manual yang dijawab memakai nilai koreksi (0-100); bila belum
//     dikoreksi, attempt ditandai NeedsManual; soal manual kosong bernilai 0
//     dan tidak perlu dikoreksi;
//   - nilai part dirata-rata berbobot, lalu diskalakan 0-100.
func ScoreAttempt(parts []GradePart, answers map[uuid.UUID]json.RawMessage, reviews map[uuid.UUID]float64) GradeResult {
	res := GradeResult{Items: map[uuid.UUID]float64{}}
	var total, weightSum float64
	for _, p := range parts {
		if len(p.Questions) == 0 {
			res.Parts = append(res.Parts, 0)
			continue
		}
		weight := p.Weight
		if weight <= 0 || math.IsNaN(weight) || math.IsInf(weight, 0) {
			weight = 1
		}
		var got float64
		for _, gq := range p.Questions {
			raw := answers[gq.ID]
			ans, err := question.DecodeAnswer(raw)
			if err != nil {
				res.Items[gq.ID] = 0
				continue // jawaban rusak = kosong
			}
			if gq.Question.Type.IsManual() {
				if manualBlank(ans) {
					res.Items[gq.ID] = 0
					continue
				}
				rv, reviewed := reviews[gq.ID]
				if !reviewed {
					res.NeedsManual = true
					res.Items[gq.ID] = -1
					continue
				}
				v := math.Min(math.Max(rv, 0), 100) / 100
				res.Items[gq.ID] = v
				got += v
				continue
			}
			r := question.Scorer{Point: 1}.Score(gq.Question, ans)
			res.Items[gq.ID] = r.Score
			got += r.Score
		}
		res.Parts = append(res.Parts, math.Round(got/float64(len(p.Questions))*100*100)/100)
		total += got / float64(len(p.Questions)) * weight
		weightSum += weight
	}
	if weightSum > 0 {
		res.Score = math.Round(total/weightSum*100*100) / 100
	}
	return res
}

// manualBlank melaporkan jawaban esai/uraian yang kosong.
func manualBlank(a question.Answer) bool {
	return strings.TrimSpace(a.Text) == "" && len(a.Images) == 0
}
