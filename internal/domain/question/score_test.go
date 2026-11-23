package question

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestScoreSingleChoice(t *testing.T) {
	q := validQuestion(TypeSingleChoice)
	s := Scorer{Point: 4, WrongPoint: -1}

	if r := s.Score(q, Answer{Choice: "B"}); !approx(r.Score, 4) || r.Correct != 1 || r.Total != 1 {
		t.Errorf("benar: %+v", r)
	}
	if r := s.Score(q, Answer{Choice: "A"}); !approx(r.Score, 0) || r.Correct != 0 {
		t.Errorf("salah: %+v", r)
	}
	if r := s.Score(q, Answer{}); !r.Blank || r.Score != 0 {
		t.Errorf("kosong: %+v", r)
	}
}

func TestScoreAbsoluteEval(t *testing.T) {
	q := validQuestion(TypeMultipleChoice)
	q.AbsoluteEval = true
	s := Scorer{Point: 6, WrongPoint: -2}

	if r := s.Score(q, Answer{Choices: []string{"A", "C"}}); !approx(r.Score, 6) {
		t.Errorf("semua benar: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"A"}}); !approx(r.Score, -2) {
		t.Errorf("sebagian: %+v", r)
	}
}

func TestScorePartial(t *testing.T) {
	q := validQuestion(TypeMultipleChoice) // kunci A, C
	s := Scorer{Point: 6}

	if r := s.Score(q, Answer{Choices: []string{"A", "C"}}); !approx(r.Score, 6) || r.Correct != 2 {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"A"}}); !approx(r.Score, 3) || r.Correct != 1 {
		t.Errorf("separuh: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"B"}}); !approx(r.Score, 0) {
		t.Errorf("salah: %+v", r)
	}
}

func TestScoreShortAnswer(t *testing.T) {
	q := validQuestion(TypeShortAnswer) // kunci Jakarta, DKI Jakarta
	s := Scorer{Point: 2}

	if r := s.Score(q, Answer{Text: "  jakarta "}); !approx(r.Score, 2) {
		t.Errorf("case-insensitive: %+v", r)
	}
	q.CaseSensitive = true
	if r := s.Score(q, Answer{Text: "jakarta"}); !approx(r.Score, 0) {
		t.Errorf("case-sensitive: %+v", r)
	}
	if r := s.Score(q, Answer{Text: "DKI Jakarta"}); !approx(r.Score, 2) {
		t.Errorf("alternatif: %+v", r)
	}
}

func TestScoreMatching(t *testing.T) {
	q := validQuestion(TypeMatching) // 1->satu, 2->dua
	s := Scorer{Point: 4}

	r := s.Score(q, Answer{Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "dua"}}})
	if !approx(r.Score, 4) || r.Correct != 2 {
		t.Errorf("penuh: %+v", r)
	}
	r = s.Score(q, Answer{Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "salah"}}})
	if !approx(r.Score, 2) || r.Correct != 1 {
		t.Errorf("separuh: %+v", r)
	}
}

func TestScoreOrdering(t *testing.T) {
	q := validQuestion(TypeOrdering) // a,b,c
	s := Scorer{Point: 3}

	if r := s.Score(q, Answer{Order: []string{"a", "b", "c"}}); !approx(r.Score, 3) {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Order: []string{"a", "c", "b"}}); !approx(r.Score, 1) {
		t.Errorf("satu posisi: %+v", r)
	}
}

func TestScoreTrueFalse(t *testing.T) {
	q := validQuestion(TypeTrueFalseMulti) // true,false
	s := Scorer{Point: 2}

	if r := s.Score(q, Answer{Booleans: []bool{true, false}}); !approx(r.Score, 2) {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Booleans: []bool{true, true}}); !approx(r.Score, 1) {
		t.Errorf("separuh: %+v", r)
	}
}

func TestScoreMatrix(t *testing.T) {
	q := validQuestion(TypeMatrixText) // 2 baris x 2 kolom
	s := Scorer{Point: 4}

	r := s.Score(q, Answer{Cells: []string{"Jakarta", "Jawa", "Medan", "Sumatra"}})
	if !approx(r.Score, 4) {
		t.Errorf("penuh: %+v", r)
	}
	r = s.Score(q, Answer{Cells: []string{"jakarta", "Jawa", "Medan", "x"}})
	if !approx(r.Score, 3) || r.Correct != 3 {
		t.Errorf("tiga benar (case-insensitive): %+v", r)
	}

	qc := validQuestion(TypeMatrixCheck) // 1 baris x 2 kolom
	if r := s.Score(qc, Answer{Checks: []bool{true, false}}); !approx(r.Score, 4) {
		t.Errorf("check penuh: %+v", r)
	}
}

func TestScoreCategorize(t *testing.T) {
	q := validQuestion(TypeCategorize) // Hewan, Tumbuhan
	s := Scorer{Point: 2}

	if r := s.Score(q, Answer{Groups: []string{"Hewan", "Tumbuhan"}}); !approx(r.Score, 2) {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Groups: []string{"Hewan", "Hewan"}}); !approx(r.Score, 1) {
		t.Errorf("separuh: %+v", r)
	}
}

func TestScoreCloze(t *testing.T) {
	q := validQuestion(TypeCloze) // Indonesia, Jakarta
	s := Scorer{Point: 2}

	if r := s.Score(q, Answer{Blanks: []string{"indonesia", "jakarta"}}); !approx(r.Score, 2) {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Blanks: []string{"Indonesia", "Bandung"}}); !approx(r.Score, 1) {
		t.Errorf("separuh: %+v", r)
	}
}

func TestScoreImageLabel(t *testing.T) {
	q := validQuestion(TypeImageLabel) // mata, hidung
	s := Scorer{Point: 2}

	if r := s.Score(q, Answer{Labels: []string{"mata", "hidung"}}); !approx(r.Score, 2) {
		t.Errorf("penuh: %+v", r)
	}
	if r := s.Score(q, Answer{Labels: []string{"mata", "telinga"}}); !approx(r.Score, 1) {
		t.Errorf("separuh: %+v", r)
	}
}

func TestScoreManual(t *testing.T) {
	s := Scorer{Point: 10}
	for _, ty := range []Type{TypeEssay, TypeAgreeDisagree} {
		r := s.Score(validQuestion(ty), Answer{Text: "jawaban"})
		if !r.Manual {
			t.Errorf("tipe %d harus manual: %+v", ty, r)
		}
		if r.Score != 0 {
			t.Errorf("tipe %d skor harus 0: %+v", ty, r)
		}
	}
}

func TestScoreBlankNotWrong(t *testing.T) {
	q := validQuestion(TypeMultipleChoice)
	q.AbsoluteEval = true
	s := Scorer{Point: 5, WrongPoint: -5}

	r := s.Score(q, Answer{})
	if !r.Blank {
		t.Fatalf("harus blank: %+v", r)
	}
	if r.Score != 0 {
		t.Errorf("blank tidak boleh kena wrong_point: %+v", r)
	}
}
