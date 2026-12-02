package service

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/domain/question"
)

func pg(key string) GradeQuestion {
	return GradeQuestion{ID: uuid.New(), Question: question.Question{
		Type: question.TypeSingleChoice, AnswerKey: question.AnswerKey{Choice: key},
	}}
}

func essay() GradeQuestion {
	return GradeQuestion{ID: uuid.New(), Question: question.Question{Type: question.TypeEssay}}
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestScoreAttemptDenominatorIsWholePaket(t *testing.T) {
	q := []GradeQuestion{pg("a"), pg("b"), pg("c"), pg("d")}
	ans := map[uuid.UUID]json.RawMessage{q[0].ID: raw(`{"choice":"a"}`)}
	got := ScoreAttempt([]GradePart{{Weight: 1, Questions: q}}, ans, nil)
	if got.Score != 25 || got.NeedsManual {
		t.Fatalf("1 dari 4 benar harus 25, dapat %+v", got)
	}
}

func TestScoreAttemptIgnoresForeignQuestions(t *testing.T) {
	q := []GradeQuestion{pg("a"), pg("b")}
	ans := map[uuid.UUID]json.RawMessage{
		q[0].ID:    raw(`{"choice":"a"}`),
		uuid.New(): raw(`{"choice":"a"}`),
	}
	got := ScoreAttempt([]GradePart{{Weight: 1, Questions: q}}, ans, nil)
	if got.Score != 50 {
		t.Fatalf("soal di luar paket tidak boleh dihitung, dapat %v", got.Score)
	}
}

func TestScoreAttemptEmptyIsZero(t *testing.T) {
	q := []GradeQuestion{pg("a"), essay()}
	got := ScoreAttempt([]GradePart{{Weight: 1, Questions: q}}, nil, nil)
	if got.Score != 0 || got.NeedsManual {
		t.Fatalf("attempt kosong harus 0 tanpa koreksi, dapat %+v", got)
	}
}

func TestScoreAttemptEssay(t *testing.T) {
	q := []GradeQuestion{pg("a"), essay()}
	ans := map[uuid.UUID]json.RawMessage{
		q[0].ID: raw(`{"choice":"a"}`),
		q[1].ID: raw(`{"text":"jawaban"}`),
	}
	parts := []GradePart{{Weight: 1, Questions: q}}
	if got := ScoreAttempt(parts, ans, nil); !got.NeedsManual {
		t.Fatalf("esai terjawab tanpa koreksi harus NeedsManual")
	}
	got := ScoreAttempt(parts, ans, map[uuid.UUID]float64{q[1].ID: 150})
	if got.NeedsManual || got.Score != 100 {
		t.Fatalf("koreksi di-clamp ke 100, dapat %+v", got)
	}
	got = ScoreAttempt(parts, ans, map[uuid.UUID]float64{q[1].ID: 50})
	if got.Score != 75 {
		t.Fatalf("(1 + 0.5)/2 = 75, dapat %v", got.Score)
	}
}

func TestScoreAttemptWeights(t *testing.T) {
	a := []GradeQuestion{pg("a")}
	b := []GradeQuestion{pg("a")}
	ans := map[uuid.UUID]json.RawMessage{a[0].ID: raw(`{"choice":"a"}`)}
	got := ScoreAttempt([]GradePart{{Weight: 3, Questions: a}, {Weight: 1, Questions: b}}, ans, nil)
	if got.Score != 75 {
		t.Fatalf("bobot 3:1 harus 75, dapat %v", got.Score)
	}
	got = ScoreAttempt([]GradePart{{Weight: 0, Questions: a}, {Weight: -2, Questions: b}}, ans, nil)
	if got.Score != 50 {
		t.Fatalf("bobot <= 0 dianggap 1, dapat %v", got.Score)
	}
}

func TestScoreAttemptBadAnswerIsBlank(t *testing.T) {
	q := []GradeQuestion{pg("a")}
	ans := map[uuid.UUID]json.RawMessage{q[0].ID: raw(`{"choice":"a","hack":1}`)}
	if got := ScoreAttempt([]GradePart{{Weight: 1, Questions: q}}, ans, nil); got.Score != 0 {
		t.Fatalf("jawaban tak valid harus 0, dapat %v", got.Score)
	}
}

func TestScoreAttemptNullBooleansNotCorrect(t *testing.T) {
	q := GradeQuestion{ID: uuid.New(), Question: question.Question{
		Type: question.TypeTrueFalseMulti, AbsoluteEval: true,
		AnswerKey: question.AnswerKey{Booleans: []bool{false, false}},
	}}
	ans := map[uuid.UUID]json.RawMessage{q.ID: raw(`{"booleans":[null,null]}`)}
	if got := ScoreAttempt([]GradePart{{Weight: 1, Questions: []GradeQuestion{q}}}, ans, nil); got.Score != 0 {
		t.Fatalf("pernyataan tidak dijawab tidak boleh dianggap benar, dapat %v", got.Score)
	}
}
