package importer

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

const testMediaID = "2cd4af58-b9b1-4217-8e48-ee701c923bc3"

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTemplateEmptySlots(t *testing.T) {
	data, err := BuildWordTemplate(TemplateInput{
		BankName: "Matematika X",
		BankCode: "MTK-X",
		Slots: []TemplateSlot{
			{Number: 1, Type: question.TypeSingleChoice, OptionCount: 4},
			{Number: 2, Type: question.TypeMultipleChoice, OptionCount: 5},
			{Number: 3, Type: question.TypeTrueFalseMulti},
			{Number: 4, Type: question.TypeMatching},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := ParseWord(data)
	if len(s.Errors) > 0 || len(s.Questions) != 4 {
		t.Fatalf("galat=%+v soal=%d", s.Errors, len(s.Questions))
	}
	// Templat yang belum diisi terbaca sebagai nomor kosong, bukan galat.
	for i, q := range s.Questions {
		if q.Number != i+1 || !q.Empty || len(q.Errors) > 0 {
			t.Fatalf("%s nomor=%d kosong=%v galat=%+v", q.Where, q.Number, q.Empty, q.Errors)
		}
	}
	// PG kosong punya 4 baris opsi A-D.
	text, err := docxText(data)
	if err != nil {
		t.Fatal(err)
	}
	// PG 4 opsi (A-D) dan PGX 5 opsi (A-E): baris "E" hanya ada sekali.
	if strings.Count(text, "\nD | ") != 2 || strings.Count(text, "\nE | ") != 1 {
		t.Fatalf("baris opsi tidak sesuai:\n%s", text)
	}
}

func TestTemplateRoundTrip(t *testing.T) {
	img := question.ImageHTML(testMediaID)
	qs := []question.Question{
		{Type: question.TypeSingleChoice,
			Payload: question.Payload{Text: `<p><b>Tebal</b> dan \(\frac{1}{2}+x^{2}\)</p><ul><li>poin</li></ul>`,
				Options: []question.Option{{Key: "A", Text: "Satu"}, {Key: "B", Text: img}}},
			AnswerKey: question.AnswerKey{Choice: "B"}},
		{Type: question.TypeMultipleChoice,
			Payload:   question.Payload{Text: "Pilih dua", Options: []question.Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}, {Key: "C", Text: "c"}}},
			AnswerKey: question.AnswerKey{Choices: []string{"A", "C"}}},
		{Type: question.TypeMatchingMany,
			Payload:   question.Payload{Text: "Jodohkan", Pairs: []question.Pair{{Left: "CPU", Right: "Prosesor"}, {Left: "RAM", Right: "Memori"}}, Distractors: []string{"Monitor"}},
			AnswerKey: question.AnswerKey{Pairs: []question.Pair{{Left: "CPU", Right: "Prosesor"}, {Left: "RAM", Right: "Memori"}}}},
		{Type: question.TypeTrueFalseMulti,
			Payload:   question.Payload{Text: "Benar salah", Statements: []question.Statement{{Text: "x"}, {Text: "y"}}},
			AnswerKey: question.AnswerKey{Booleans: []bool{true, false}}},
		{Type: question.TypeShortAnswer, Payload: question.Payload{Text: "Tahun?"}, AnswerKey: question.AnswerKey{Texts: []string{"1945", "seribu"}}},
		{Type: question.TypeOrdering, Payload: question.Payload{Text: "Urutkan", Items: []string{"a", "b", "c"}}, AnswerKey: question.AnswerKey{Order: []string{"a", "b", "c"}}},
		{Type: question.TypeMatrixCheck,
			Payload:   question.Payload{Text: "Centang", Columns: []string{"Logam", "Nonlogam"}, Rows: []question.MatrixRow{{Label: "Besi", Cells: []string{"", ""}}}},
			AnswerKey: question.AnswerKey{Checks: []bool{true, false}}},
		{Type: question.TypeCategorize,
			Payload:   question.Payload{Text: "Kelompokkan", Categories: []question.Category{{Name: "Hewan", Items: []string{"Kucing"}}, {Name: "Tumbuhan", Items: []string{"Mawar"}}}},
			AnswerKey: question.AnswerKey{Groups: []string{"Hewan", "Tumbuhan"}}},
		{Type: question.TypeCloze, Payload: question.Payload{ClozeText: "Ibu kota {{1}} adalah {{2}}.", Blanks: []question.Blank{{Index: 1, Text: "Indonesia"}, {Index: 2, Text: "Jakarta"}}},
			AnswerKey: question.AnswerKey{Blanks: []string{"Indonesia", "Jakarta"}}},
		{Type: question.TypeEssay, Payload: question.Payload{Text: `Hitung \(\sqrt{16}\)`}, AnswerKey: question.AnswerKey{Reference: "Empat"}},
	}
	var slots []TemplateSlot
	for i := range qs {
		slots = append(slots, TemplateSlot{Number: i + 1, Type: qs[i].Type, Question: &qs[i]})
	}
	pngData := pngBytes(t)
	data, err := BuildWordTemplate(TemplateInput{BankName: "Uji", BankCode: "U", Slots: slots,
		LoadImage: func(id string) ([]byte, string, error) { return pngData, "image/png", nil }})
	if err != nil {
		t.Fatal(err)
	}
	s := ParseWord(data)
	if len(s.Errors) > 0 || len(s.Questions) != len(qs) {
		t.Fatalf("galat=%+v soal=%d", s.Errors, len(s.Questions))
	}
	if len(s.Images) != 0 {
		t.Fatalf("gambar Media lama harus dipakai ulang, bukan diunggah lagi: %d", len(s.Images))
	}
	for i, got := range s.Questions {
		if len(got.Errors) > 0 {
			t.Fatalf("%s galat: %+v", got.Where, got.Errors)
		}
		want, _ := json.Marshal(qs[i])
		have, _ := json.Marshal(got.Question)
		if string(want) != string(have) {
			t.Errorf("soal %d berubah setelah unduh-unggah:\ningin %s\ndapat %s", i+1, want, have)
		}
	}
}

// Editor juga menerima penanda [1]; kuncinya harus ikut di templat.
func TestTemplateClozeBrackets(t *testing.T) {
	q := question.Question{Type: question.TypeCloze,
		Payload:   question.Payload{ClozeText: "Ibu kota [1] adalah [2].", Blanks: []question.Blank{{Index: 1, Text: "Indonesia"}, {Index: 2, Text: "Jakarta"}}},
		AnswerKey: question.AnswerKey{Blanks: []string{"Indonesia", "Jakarta"}}}
	data, err := BuildWordTemplate(TemplateInput{BankName: "Uji", BankCode: "U", Slots: []TemplateSlot{{Number: 1, Type: q.Type, Question: &q}}})
	if err != nil {
		t.Fatal(err)
	}
	s := ParseWord(data)
	if len(s.Questions) != 1 || len(s.Questions[0].Errors) > 0 {
		t.Fatalf("soal tidak terbaca: %+v", s)
	}
	if got := s.Questions[0].Question.AnswerKey.Blanks; strings.Join(got, ",") != "Indonesia,Jakarta" {
		t.Fatalf("kunci berubah: %v", got)
	}
}

func TestTemplateReplacedImageIsNew(t *testing.T) {
	ref, same := mediaRefFromDesc(mediaDescPrefix+testMediaID+":00000000", []byte("gambar lain"))
	if ref != testMediaID || same {
		t.Fatalf("gambar yang diganti harus dianggap baru: ref=%q same=%v", ref, same)
	}
}

func TestLatexToOMMLRoundTrip(t *testing.T) {
	for _, latex := range []string{
		`\frac{a+b}{c}`,
		`{x}^{2}+{y}_{1}`,
		`\sqrt[3]{8}`,
		`\sum_{i=1}^{n} i`,
		`\lim_{x\to 0} x`,
		`\sin \theta`,
		`\left(x+1\right)`,
		`\begin{pmatrix}a & b \\ c & d\end{pmatrix}`,
		`\vec{v}`,
		`\text{luas}=\pi r`,
	} {
		omml, ok := latexToOMML(latex)
		if !ok {
			t.Fatalf("%s tidak didukung", latex)
		}
		var n xnode
		if err := xmlUnmarshal([]byte(`<m:oMath `+testNS+`>`+omml+`</m:oMath>`), &n); err != nil {
			t.Fatalf("%s: xml %v", latex, err)
		}
		back, un := ommlToLatex(&n)
		o2, _ := latexToOMML(back)
		if len(un) > 0 || o2 != omml {
			t.Errorf("%s -> %s -> %s (unsupported %v)", latex, omml, back, un)
		}
	}
	if _, ok := latexToOMML(`\begin{cases} a \end{cases}`); ok {
		t.Fatal("cases belum didukung, harus ok=false")
	}
}

// Peserta memilih teks label, jadi titik gambar hasil impor harus memakai
// teks yang sama dengan kuncinya.
func TestWordImageLabelKeyMatches(t *testing.T) {
	q := question.Question{Type: question.TypeImageLabel,
		Payload:   question.Payload{Text: "Beri label", ImageID: testMediaID, Labels: []question.LabelPoint{{Key: "Jantung"}, {Key: "Paru"}}},
		AnswerKey: question.AnswerKey{Labels: []string{"Jantung", "Paru"}}}
	png := pngBytes(t)
	data, err := BuildWordTemplate(TemplateInput{BankName: "Uji", BankCode: "U",
		Slots:     []TemplateSlot{{Number: 1, Type: q.Type, Question: &q}},
		LoadImage: func(string) ([]byte, string, error) { return png, "image/png", nil }})
	if err != nil {
		t.Fatal(err)
	}
	s := ParseWord(data)
	if len(s.Errors) > 0 || len(s.Questions) != 1 {
		t.Fatalf("berkas: %+v, soal %d", s.Errors, len(s.Questions))
	}
	got := s.Questions[0].Question
	var picked []string
	for _, l := range got.Payload.Labels {
		picked = append(picked, l.Key)
	}
	if r := (question.Scorer{}).Score(got, question.Answer{Labels: picked}); r.Total != 2 || r.Correct != 2 {
		t.Fatalf("label dipilih benar semua %v: %+v, kunci %v", picked, r, got.AnswerKey.Labels)
	}
}
