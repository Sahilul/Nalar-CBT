package service

import (
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

const xssImg = `<img src=x onerror=alert(1)>`

func hasXSS(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "onerror") || strings.Contains(low, "<script")
}

// Isian pasangan, item, kolom, baris, dan kategori disaring saat simpan, dan
// kuncinya disaring dengan fungsi yang sama sehingga jawaban benar tetap
// bernilai penuh.
func TestNormalizeQuestionHTMLFields(t *testing.T) {
	t.Run("menjodohkan", func(t *testing.T) {
		in := QuestionInput{Type: question.TypeMatchingMany}
		in.Payload.Text = "Jodohkan"
		in.Payload.Pairs = []question.Pair{{Left: xssImg + "Kiri", Right: "Kanan"}, {Left: "Dua", Right: "<b>Tiga</b>" + xssImg}}
		in.Payload.Distractors = []string{xssImg}
		in.AnswerKey.Pairs = append([]question.Pair(nil), in.Payload.Pairs...)
		normalizeQuestionHTML(&in)
		if err := validateQuestionInput(in); err != nil {
			t.Fatal(err)
		}
		for _, p := range in.Payload.Pairs {
			if hasXSS(p.Left) || hasXSS(p.Right) {
				t.Errorf("pasangan masih berbahaya: %+v", p)
			}
		}
		if hasXSS(in.Payload.Distractors[0]) {
			t.Errorf("pengecoh masih berbahaya: %q", in.Payload.Distractors[0])
		}
		// Peserta mengirim teks persis seperti yang diterimanya.
		ans := question.Answer{Pairs: in.Payload.Pairs}
		q := question.Question{Type: in.Type, Payload: in.Payload, AnswerKey: in.AnswerKey}
		if r := (question.Scorer{Point: 1}).Score(q, ans); r.Correct != r.Total || r.Total != 2 {
			t.Errorf("kunci tidak cocok setelah disaring: %+v", r)
		}
	})
	t.Run("mengurutkan", func(t *testing.T) {
		in := QuestionInput{Type: question.TypeOrdering}
		in.Payload.Text = "Urutkan"
		in.Payload.Items = []string{"Satu " + xssImg, "Dua"}
		in.AnswerKey.Order = []string{"Satu " + xssImg, "Dua"}
		normalizeQuestionHTML(&in)
		if hasXSS(in.Payload.Items[0]) || hasXSS(in.AnswerKey.Order[0]) {
			t.Fatalf("item masih berbahaya: %q / %q", in.Payload.Items[0], in.AnswerKey.Order[0])
		}
		if in.Payload.Items[0] != in.AnswerKey.Order[0] {
			t.Errorf("item %q dan kunci %q berbeda", in.Payload.Items[0], in.AnswerKey.Order[0])
		}
	})
	t.Run("mengelompokkan dan matrix", func(t *testing.T) {
		in := QuestionInput{Type: question.TypeCategorize}
		in.Payload.Text = "Kelompokkan"
		in.Payload.Categories = []question.Category{{Name: "A" + xssImg, Items: []string{xssImg + "x"}}, {Name: "B", Items: []string{"y"}}}
		in.AnswerKey.Groups = []string{"A" + xssImg, "B"}
		in.Payload.Columns = []string{xssImg}
		in.Payload.Rows = []question.MatrixRow{{Label: xssImg}}
		normalizeQuestionHTML(&in)
		c := in.Payload.Categories[0]
		if hasXSS(c.Name) || hasXSS(c.Items[0]) || hasXSS(in.Payload.Columns[0]) || hasXSS(in.Payload.Rows[0].Label) {
			t.Fatalf("isian masih berbahaya: %+v", in.Payload)
		}
		if in.AnswerKey.Groups[0] != c.Name {
			t.Errorf("kunci kelompok %q tidak sama dengan nama kategori %q", in.AnswerKey.Groups[0], c.Name)
		}
	})
	t.Run("teks aman tidak berubah", func(t *testing.T) {
		in := QuestionInput{Type: question.TypeMatching}
		in.Payload.Pairs = []question.Pair{{Left: "Tom's & Jerry", Right: "<p>Kucing</p>"}}
		in.AnswerKey.Pairs = []question.Pair{{Left: "Tom's & Jerry", Right: "<p>Kucing</p>"}}
		normalizeQuestionHTML(&in)
		if in.Payload.Pairs[0].Left != "Tom's & Jerry" || in.AnswerKey.Pairs[0].Right != "<p>Kucing</p>" {
			t.Errorf("teks aman ikut berubah: %+v", in.Payload.Pairs[0])
		}
	})
}
