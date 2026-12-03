package service

import (
	"math"
	"testing"

	"nalar/internal/domain/question"
)

func TestReliabilityKR20(t *testing.T) {
	// 5 peserta x 3 butir benar/salah. Hitung tangan:
	// var total = 1.36, Σpq = 0.16+0.24+0.24 = 0.64,
	// KR-20 = 3/2 × (1 - 0.64/1.36) = 0.794118.
	m := [][]float64{{1, 1, 1}, {1, 1, 0}, {1, 0, 0}, {0, 0, 0}, {1, 1, 1}}
	r, method := reliability(m)
	if method != ReliabilityKR20 {
		t.Errorf("rumus = %q, mau KR-20", method)
	}
	if math.Abs(r-0.794118) > 1e-5 {
		t.Errorf("KR-20 = %v, mau 0.794118", r)
	}
}

func TestReliabilityAlpha(t *testing.T) {
	// Butir uraian (0-1) membuat rumus menjadi Cronbach alpha.
	// total = 2, 1.5, 0.5, 0 → var 0.625; var butir 0.25 + 0.125.
	// alpha = 2 × (1 - 0.375/0.625) = 0.8.
	m := [][]float64{{1, 1}, {1, 0.5}, {0, 0.5}, {0, 0}}
	r, method := reliability(m)
	if method != ReliabilityAlpha {
		t.Errorf("rumus = %q, mau Cronbach alpha", method)
	}
	if math.Abs(r-0.8) > 1e-9 {
		t.Errorf("alpha = %v, mau 0.8", r)
	}
}

func TestReliabilityEdgeCases(t *testing.T) {
	if r, _ := reliability(nil); r != 0 {
		t.Errorf("tanpa data = %v", r)
	}
	if r, _ := reliability([][]float64{{1}, {0}}); r != 0 {
		t.Errorf("satu butir = %v, mau 0", r)
	}
	if r, _ := reliability([][]float64{{1, 1}, {1, 1}}); r != 0 {
		t.Errorf("ragam total 0 = %v, mau 0", r)
	}
	// Butir yang saling berlawanan: alpha negatif ditulis 0.
	if r, _ := reliability([][]float64{{1, 0}, {0, 1}, {1, 0}, {0, 1}}); r != 0 {
		t.Errorf("negatif = %v, mau 0", r)
	}
}

func TestIsAnswerCorrectUsesDecodeAnswer(t *testing.T) {
	q := question.Question{Type: question.TypeTrueFalseMulti, AnswerKey: question.AnswerKey{Booleans: []bool{false, false}}}
	if isAnswerCorrect(q, []byte(`{"booleans":[null,null]}`)) {
		t.Error("pernyataan yang belum dijawab (null) tidak boleh dihitung benar")
	}
	if !isAnswerCorrect(q, []byte(`{"booleans":[false,false]}`)) {
		t.Error("jawaban benar harus dihitung benar")
	}
	if isAnswerCorrect(q, nil) {
		t.Error("tidak menjawab = salah")
	}
}

func TestItemScoreEssay(t *testing.T) {
	q := question.Question{Type: question.TypeEssay}
	if hit, score := itemScore(q, []byte(`{"text":"isi"}`), 80, true); hit != 0.8 || score != 0.8 {
		t.Errorf("uraian dikoreksi 80 = %v/%v, mau 0.8", hit, score)
	}
	if hit, score := itemScore(q, []byte(`{"text":"  "}`), 80, true); hit != 0 || score != 0 {
		t.Errorf("uraian kosong = %v/%v, mau 0", hit, score)
	}
	mc := question.Question{Type: question.TypeMultipleChoice, AnswerKey: question.AnswerKey{Choices: []string{"A", "C"}}}
	if hit, score := itemScore(mc, []byte(`{"choices":["A"]}`), 0, false); hit != 0 || score != 0.5 {
		t.Errorf("PG kompleks separuh = %v/%v, mau hit 0, skor 0.5", hit, score)
	}
}
