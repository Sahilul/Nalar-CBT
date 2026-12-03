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

func TestScoreMultipleChoiceWrongPicks(t *testing.T) {
	q := validQuestion(TypeMultipleChoice) // kunci A, C dari A, B, C
	s := Scorer{Point: 6}

	if r := s.Score(q, Answer{Choices: []string{"A", "B", "C"}}); !approx(r.Score, 3) {
		t.Errorf("centang semua: benar 2 - salah 1 = 1/2: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"A", "B"}}); !approx(r.Score, 0) {
		t.Errorf("satu benar satu salah = 0: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"A", "A", "A"}}); !approx(r.Score, 3) {
		t.Errorf("pilihan berulang dihitung sekali: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"B", "D", "E"}}); !approx(r.Score, 0) {
		t.Errorf("salah semua tidak negatif: %+v", r)
	}

	q.AbsoluteEval = true
	s = Scorer{Point: 6, WrongPoint: -2}
	if r := s.Score(q, Answer{Choices: []string{"A", "B", "C"}}); !approx(r.Score, -2) {
		t.Errorf("mutlak: kelebihan pilihan bukan jawaban persis: %+v", r)
	}
	if r := s.Score(q, Answer{Choices: []string{"C", "A"}}); !approx(r.Score, 6) {
		t.Errorf("mutlak: persis sama (urutan bebas): %+v", r)
	}
}

func TestScoreMatchingAbuse(t *testing.T) {
	for _, ty := range []Type{TypeMatching, TypeMatchingMany} {
		q := validQuestion(ty) // 1->satu, 2->dua
		s := Scorer{Point: 4}

		all := Answer{Pairs: []Pair{
			{Left: "1", Right: "satu"}, {Left: "1", Right: "dua"},
			{Left: "2", Right: "satu"}, {Left: "2", Right: "dua"},
		}}
		if r := s.Score(q, all); !approx(r.Score, 2) || r.Correct != 1 {
			t.Errorf("tipe %d semua kombinasi: hanya pasangan pertama tiap kiri dinilai: %+v", ty, r)
		}
		rep := Answer{Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "1", Right: "satu"}, {Left: "1", Right: "satu"}}}
		if r := s.Score(q, rep); !approx(r.Score, 2) || r.Correct != 1 {
			t.Errorf("tipe %d pasangan berulang tidak melebihi: %+v", ty, r)
		}
		many := make([]Pair, 0, 200)
		for i := 0; i < 200; i++ {
			many = append(many, Pair{Left: "1", Right: "satu"})
		}
		if r := s.Score(q, Answer{Pairs: many}); r.Score > 4 {
			t.Errorf("tipe %d skor melebihi poin: %+v", ty, r)
		}
	}
}

func TestDecodeAnswerRejectsDuplicateLeft(t *testing.T) {
	_, err := DecodeAnswer([]byte(`{"pairs":[{"left":"1","right":"satu"},{"left":"1","right":"dua"}]}`))
	if err == nil {
		t.Fatal("sisi kiri ganda harus ditolak")
	}
	if _, err := DecodeAnswer([]byte(`{"pairs":[{"left":"1","right":"satu"},{"left":"2","right":"satu"}]}`)); err != nil {
		t.Fatalf("kanan sama untuk kiri berbeda boleh: %v", err)
	}
}

func TestScoreClamp(t *testing.T) {
	q := validQuestion(TypeMultipleChoice)
	q.AbsoluteEval = true
	s := Scorer{Point: 2, WrongPoint: -1}
	if r := s.Score(q, Answer{Choices: []string{"B"}}); !approx(r.Score, -1) {
		t.Errorf("WrongPoint tetap berlaku: %+v", r)
	}
	if got := (Scorer{Point: 2, WrongPoint: -1}).clamp(5); !approx(got, 2) {
		t.Errorf("batas atas: %v", got)
	}
	if got := (Scorer{Point: 2, WrongPoint: -1}).clamp(-3); !approx(got, -1) {
		t.Errorf("batas bawah: %v", got)
	}
	if got := (Scorer{Point: 2}).clamp(-3); !approx(got, 0) {
		t.Errorf("tanpa WrongPoint tidak negatif: %v", got)
	}
}

func TestScoreMatrixCheckRows(t *testing.T) {
	// 3 baris x 4 kolom, satu jawaban benar per baris.
	q := Question{Type: TypeMatrixCheck,
		Payload: Payload{Text: "Centang.", Columns: []string{"A", "B", "C", "D"}, Rows: []MatrixRow{
			{Label: "r1", Cells: []string{"", "", "", ""}},
			{Label: "r2", Cells: []string{"", "", "", ""}},
			{Label: "r3", Cells: []string{"", "", "", ""}},
		}},
		AnswerKey: AnswerKey{Checks: []bool{
			true, false, false, false,
			false, true, false, false,
			false, false, true, false,
		}}}
	s := Scorer{Point: 3}

	blank := Answer{Checks: make([]bool, 12)}
	if r := s.Score(q, blank); !r.Blank || r.Score != 0 {
		t.Errorf("semua false = kosong: %+v", r)
	}
	full := Answer{Checks: append([]bool(nil), q.AnswerKey.Checks...)}
	if r := s.Score(q, full); !approx(r.Score, 3) || r.Total != 3 {
		t.Errorf("penuh: %+v", r)
	}
	oneRow := Answer{Checks: []bool{
		true, false, false, false,
		false, false, false, false,
		false, false, false, false,
	}}
	if r := s.Score(q, oneRow); !approx(r.Score, 1) || r.Correct != 1 {
		t.Errorf("satu baris benar, baris lain kosong salah: %+v", r)
	}
	extra := Answer{Checks: []bool{
		true, true, false, false,
		false, true, false, false,
		false, false, true, false,
	}}
	if r := s.Score(q, extra); !approx(r.Score, 2) || r.Correct != 2 {
		t.Errorf("centang lebih di baris 1 membuat baris itu salah: %+v", r)
	}
	all := Answer{Checks: []bool{true, true, true, true, true, true, true, true, true, true, true, true}}
	if r := s.Score(q, all); !approx(r.Score, 0) {
		t.Errorf("centang semua = 0: %+v", r)
	}
}

func TestScoreShortAnswerNormalize(t *testing.T) {
	q := Question{Type: TypeShortAnswer, Payload: Payload{Text: "?"}, AnswerKey: AnswerKey{Texts: []string{"3.5", "Bung Karno"}}}
	s := Scorer{Point: 1}
	cases := map[string]float64{
		"3,5":         1,
		"3.50":        1,
		" 3.5. ":      1,
		"3.6":         0,
		"bung  karno": 1,
		"Bung Karno":  1,
		"Bung Karno.": 1,
		"Bung Karno!": 1,
		"BungKarno":   0,
	}
	for in, want := range cases {
		if r := s.Score(q, Answer{Text: in}); !approx(r.Score, want) {
			t.Errorf("%q: skor %v, mau %v", in, r.Score, want)
		}
	}
}
