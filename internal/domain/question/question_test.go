package question

import (
	"errors"
	"testing"
)

func validQuestion(t Type) Question {
	switch t {
	case TypeSingleChoice:
		return Question{Type: t,
			Payload:   Payload{Text: "2+2?", Options: []Option{{Key: "A", Text: "3"}, {Key: "B", Text: "4"}}},
			AnswerKey: AnswerKey{Choice: "B"}}
	case TypeEssay:
		return Question{Type: t, Payload: Payload{Text: "Jelaskan fotosintesis."}, AnswerKey: AnswerKey{Reference: "Proses..."}}
	case TypeListening:
		return Question{Type: t,
			Payload:   Payload{Text: "Dengarkan audio.", AudioID: "aud-1", MaxPlay: 2, Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}},
			AnswerKey: AnswerKey{Choice: "A"}}
	case TypeMultipleChoice:
		return Question{Type: t,
			Payload:   Payload{Text: "Pilih bilangan genap.", Options: []Option{{Key: "A", Text: "2"}, {Key: "B", Text: "3"}, {Key: "C", Text: "4"}}},
			AnswerKey: AnswerKey{Choices: []string{"A", "C"}}}
	case TypeMatching:
		return Question{Type: t,
			Payload:   Payload{Text: "Jodohkan.", Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "dua"}}},
			AnswerKey: AnswerKey{Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "dua"}}}}
	case TypeShortAnswer:
		return Question{Type: t, Payload: Payload{Text: "Ibu kota Indonesia?"}, AnswerKey: AnswerKey{Texts: []string{"Jakarta", "DKI Jakarta"}}}
	case TypeOrdering:
		return Question{Type: t,
			Payload:   Payload{Text: "Urutkan.", Items: []string{"a", "b", "c"}},
			AnswerKey: AnswerKey{Order: []string{"a", "b", "c"}}}
	case TypeTrueFalseMulti:
		return Question{Type: t,
			Payload:   Payload{Text: "Tentukan B/S.", Statements: []Statement{{Text: "Air mendidih 100C"}, {Text: "Matahari mengorbit bumi"}}},
			AnswerKey: AnswerKey{Booleans: []bool{true, false}}}
	case TypeAgreeDisagree:
		return Question{Type: t,
			Payload:   Payload{Text: "Setuju?", Statements: []Statement{{Text: "Ujian online lebih efektif"}}},
			AnswerKey: AnswerKey{Reference: "Argumen..."}}
	case TypeMatchingMany:
		return Question{Type: t,
			Payload:   Payload{Text: "Jodohkan banyak.", Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "dua"}}, Distractors: []string{"tiga"}},
			AnswerKey: AnswerKey{Pairs: []Pair{{Left: "1", Right: "satu"}, {Left: "2", Right: "dua"}}}}
	case TypeMatrixText:
		return Question{Type: t,
			Payload:   Payload{Text: "Isi tabel.", Columns: []string{"Kota", "Pulau"}, Rows: []MatrixRow{{Label: "r1", Cells: []string{"", ""}}, {Label: "r2", Cells: []string{"", ""}}}},
			AnswerKey: AnswerKey{Cells: []string{"Jakarta", "Jawa", "Medan", "Sumatra"}}}
	case TypeMatrixCheck:
		return Question{Type: t,
			Payload:   Payload{Text: "Centang.", Columns: []string{"A", "B"}, Rows: []MatrixRow{{Label: "r1", Cells: []string{"", ""}}}},
			AnswerKey: AnswerKey{Checks: []bool{true, false}}}
	case TypeCategorize:
		return Question{Type: t,
			Payload:   Payload{Text: "Kelompokkan.", Categories: []Category{{Name: "Hewan", Items: []string{"kucing"}}, {Name: "Tumbuhan", Items: []string{"mawar"}}}},
			AnswerKey: AnswerKey{Groups: []string{"Hewan", "Tumbuhan"}}}
	case TypeCloze:
		return Question{Type: t,
			Payload:   Payload{ClozeText: "Ibukota {{1}} adalah {{2}}.", Blanks: []Blank{{Index: 1, Text: "Indonesia"}, {Index: 2, Text: "Jakarta"}}},
			AnswerKey: AnswerKey{Blanks: []string{"Indonesia", "Jakarta"}}}
	case TypeImageLabel:
		return Question{Type: t,
			Payload:   Payload{Text: "Beri label.", ImageID: "img-1", Labels: []LabelPoint{{Key: "L1", X: 10, Y: 20}, {Key: "L2", X: 30, Y: 40}}},
			AnswerKey: AnswerKey{Labels: []string{"mata", "hidung"}}}
	}
	return Question{}
}

func TestAllTypesValid(t *testing.T) {
	types := AllTypes()
	if len(types) != 15 {
		t.Fatalf("AllTypes() = %d, want 15", len(types))
	}
	for _, ty := range types {
		q := validQuestion(ty)
		if q.Type != ty {
			t.Fatalf("validQuestion(%d) tidak mengembalikan tipe yang diminta", ty)
		}
		if err := q.Validate(); err != nil {
			t.Errorf("tipe %d (%s) seharusnya valid, dapat: %v", ty, ty, err)
		}
	}
}

func dupLeft(t Type) Question {
	pairs := []Pair{{Left: "Hewan", Right: "Kucing"}, {Left: " Hewan", Right: "Ayam"}}
	return Question{Type: t, Payload: Payload{Text: "t", Pairs: pairs}, AnswerKey: AnswerKey{Pairs: pairs}}
}

func TestAllTypesInvalid(t *testing.T) {
	cases := []struct {
		name string
		q    Question
	}{
		{"tipe tidak dikenal", Question{Type: 99}},
		{"pg tanpa teks", Question{Type: TypeSingleChoice, Payload: Payload{Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}, AnswerKey: AnswerKey{Choice: "A"}}},
		{"pg satu opsi", Question{Type: TypeSingleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}}}, AnswerKey: AnswerKey{Choice: "A"}}},
		{"pg opsi duplikat", Question{Type: TypeSingleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "A", Text: "y"}}}, AnswerKey: AnswerKey{Choice: "A"}}},
		{"pg kunci kosong", Question{Type: TypeSingleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}}},
		{"pg kunci bukan opsi", Question{Type: TypeSingleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}, AnswerKey: AnswerKey{Choice: "Z"}}},
		{"esai tanpa teks", Question{Type: TypeEssay}},
		{"pgx tanpa kunci", Question{Type: TypeMultipleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}}},
		{"pgx kunci bukan opsi", Question{Type: TypeMultipleChoice, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}, AnswerKey: AnswerKey{Choices: []string{"Z"}}}},
		{"menjodohkan satu pasangan", Question{Type: TypeMatching, Payload: Payload{Text: "t", Pairs: []Pair{{Left: "1", Right: "a"}}}, AnswerKey: AnswerKey{Pairs: []Pair{{Left: "1", Right: "a"}}}}},
		{"menjodohkan kunci beda jumlah", Question{Type: TypeMatching, Payload: Payload{Text: "t", Pairs: []Pair{{Left: "1", Right: "a"}, {Left: "2", Right: "b"}}}, AnswerKey: AnswerKey{Pairs: []Pair{{Left: "1", Right: "a"}}}}},
		{"menjodohkan kiri ganda", dupLeft(TypeMatching)},
		{"menjodohkan banyak kiri ganda", dupLeft(TypeMatchingMany)},
		{"isian tanpa kunci", Question{Type: TypeShortAnswer, Payload: Payload{Text: "t"}}},
		{"isian kunci kosong", Question{Type: TypeShortAnswer, Payload: Payload{Text: "t"}, AnswerKey: AnswerKey{Texts: []string{" "}}}},
		{"mengurutkan satu item", Question{Type: TypeOrdering, Payload: Payload{Text: "t", Items: []string{"a"}}, AnswerKey: AnswerKey{Order: []string{"a"}}}},
		{"mengurutkan kunci beda", Question{Type: TypeOrdering, Payload: Payload{Text: "t", Items: []string{"a", "b"}}, AnswerKey: AnswerKey{Order: []string{"a"}}}},
		{"bnr tanpa pernyataan", Question{Type: TypeTrueFalseMulti, Payload: Payload{Text: "t"}}},
		{"bnr kunci beda", Question{Type: TypeTrueFalseMulti, Payload: Payload{Text: "t", Statements: []Statement{{Text: "a"}, {Text: "b"}}}, AnswerKey: AnswerKey{Booleans: []bool{true}}}},
		{"stj tanpa argumen", Question{Type: TypeAgreeDisagree, Payload: Payload{Text: "t"}}},
		{"matrix tanpa kolom", Question{Type: TypeMatrixText, Payload: Payload{Text: "t", Rows: []MatrixRow{{Label: "r", Cells: []string{}}}}}},
		{"matrix sel tidak cocok", Question{Type: TypeMatrixText, Payload: Payload{Text: "t", Columns: []string{"a", "b"}, Rows: []MatrixRow{{Label: "r", Cells: []string{"x"}}}}}},
		{"matrix kunci beda", Question{Type: TypeMatrixText, Payload: Payload{Text: "t", Columns: []string{"a"}, Rows: []MatrixRow{{Label: "r", Cells: []string{"x"}}}}, AnswerKey: AnswerKey{Cells: []string{"x", "y"}}}},
		{"matrix check kunci beda", Question{Type: TypeMatrixCheck, Payload: Payload{Text: "t", Columns: []string{"a"}, Rows: []MatrixRow{{Label: "r", Cells: []string{""}}}}, AnswerKey: AnswerKey{Checks: []bool{true, false}}}},
		{"kategori satu", Question{Type: TypeCategorize, Payload: Payload{Text: "t", Categories: []Category{{Name: "A", Items: []string{"x"}}}}, AnswerKey: AnswerKey{Groups: []string{"A"}}}},
		{"kategori tanpa item", Question{Type: TypeCategorize, Payload: Payload{Text: "t", Categories: []Category{{Name: "A"}, {Name: "B", Items: []string{"y"}}}}, AnswerKey: AnswerKey{Groups: []string{"A", "B"}}}},
		{"kategori kunci beda", Question{Type: TypeCategorize, Payload: Payload{Text: "t", Categories: []Category{{Name: "A", Items: []string{"x"}}, {Name: "B", Items: []string{"y"}}}}, AnswerKey: AnswerKey{Groups: []string{"A"}}}},
		{"cloze tanpa teks", Question{Type: TypeCloze, Payload: Payload{Blanks: []Blank{{Index: 1, Text: "x"}}}, AnswerKey: AnswerKey{Blanks: []string{"x"}}}},
		{"cloze kunci beda", Question{Type: TypeCloze, Payload: Payload{ClozeText: "a {{1}}", Blanks: []Blank{{Index: 1, Text: "x"}}}, AnswerKey: AnswerKey{Blanks: []string{"x", "y"}}}},
		{"image label tanpa gambar", Question{Type: TypeImageLabel, Payload: Payload{Text: "t", Labels: []LabelPoint{{Key: "L1"}}}, AnswerKey: AnswerKey{Labels: []string{"a"}}}},
		{"image label kunci beda", Question{Type: TypeImageLabel, Payload: Payload{Text: "t", ImageID: "i", Labels: []LabelPoint{{Key: "L1"}, {Key: "L2"}}}, AnswerKey: AnswerKey{Labels: []string{"a"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.q.Validate()
			if err == nil {
				t.Fatalf("seharusnya tidak valid, tapi lolos")
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("error harus membungkus ErrInvalid, dapat: %v", err)
			}
		})
	}
}

func TestLegacyImageChoice(t *testing.T) {
	if Type(15).Valid() {
		t.Fatal("tipe 15 sudah dihapus, tidak boleh valid")
	}
	if LegacyType(15) != TypeSingleChoice {
		t.Fatalf("LegacyType(15) = %v, ingin PG", LegacyType(15))
	}
	if LegacyType(TypeEssay) != TypeEssay {
		t.Fatal("tipe lain tidak boleh berubah")
	}
}

func TestIncomplete(t *testing.T) {
	lst := Question{Type: TypeListening, Payload: Payload{Text: "t", Options: []Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}}, AnswerKey: AnswerKey{Choice: "A"}}
	if err := lst.Validate(); err != nil {
		t.Fatalf("listening tanpa audio boleh disimpan: %v", err)
	}
	if got := lst.Incomplete(); len(got) != 1 {
		t.Fatalf("listening tanpa audio harus belum lengkap: %v", got)
	}
	lbl := Question{Type: TypeImageLabel, Payload: Payload{ImageID: "i", Labels: []LabelPoint{{Key: "L1"}}}, AnswerKey: AnswerKey{Labels: []string{"a"}}}
	if got := lbl.Incomplete(); len(got) != 1 {
		t.Fatalf("label tanpa posisi harus belum lengkap: %v", got)
	}
	if got := validQuestion(TypeImageLabel).Incomplete(); len(got) != 0 {
		t.Fatalf("label berposisi sudah lengkap: %v", got)
	}
}

func TestTypeMetadata(t *testing.T) {
	if got := TypeSingleChoice.String(); got != "Pilihan ganda" {
		t.Errorf("String() = %q", got)
	}
	if !TypeEssay.IsManual() || TypeSingleChoice.IsManual() {
		t.Error("IsManual salah")
	}
	if ty, ok := FromCode("PGX"); !ok || ty != TypeMultipleChoice {
		t.Errorf("FromCode(PGX) = %v, %v", ty, ok)
	}
	if _, ok := FromCode("XXX"); ok {
		t.Error("FromCode(XXX) seharusnya gagal")
	}
	if ty, ok := FromSlug("cloze"); !ok || ty != TypeCloze {
		t.Errorf("FromSlug(cloze) = %v, %v", ty, ok)
	}
	if Type(0).Valid() || Type(17).Valid() {
		t.Error("Valid() harus false di luar 1..16")
	}
}

func TestParseRoundTrip(t *testing.T) {
	q := validQuestion(TypeMultipleChoice)
	pj, err := q.MarshalPayload()
	if err != nil {
		t.Fatal(err)
	}
	aj, err := q.MarshalAnswerKey()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(TypeMultipleChoice, pj, aj)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got.AnswerKey.Choices) != 2 {
		t.Fatalf("kunci hilang: %+v", got.AnswerKey)
	}
	if _, err := Parse(TypeMultipleChoice, []byte("{"), aj); err == nil {
		t.Error("payload JSON rusak seharusnya error")
	}
	if _, err := Parse(TypeMultipleChoice, pj, []byte("{")); err == nil {
		t.Error("kunci JSON rusak seharusnya error")
	}
}
