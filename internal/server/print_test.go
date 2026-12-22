package server

import (
	"bytes"
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/domain/question"
	"nalar/internal/service"
	"nalar/internal/web"
)

func printHTML(t *testing.T, q service.Question, withKey bool) string {
	t.Helper()
	pq := printQuestionFrom(q, 1)
	b := web.PrintBank{Name: "Uji", Questions: []web.PrintQuestion{pq}, WithKey: withKey}
	if withKey {
		b.KeyLines = []string{printKeyLine(q, pq)}
	}
	var buf bytes.Buffer
	if err := web.PrintPage(b).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Contains(html, "templ.Raw") {
		t.Errorf("kode templat ikut tercetak")
	}
	return html[strings.Index(html, `<div class="q">`):]
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func printText(html string) string {
	return strings.Join(strings.Fields(tagRe.ReplaceAllString(html, " ")), " ")
}

func printSample(t question.Type, p question.Payload, k question.AnswerKey) service.Question {
	p.Text = "<p>Soal</p>"
	return service.Question{ID: uuid.New(), Type: t, Payload: p, AnswerKey: k}
}

func TestPrintOptions(t *testing.T) {
	q := printSample(question.TypeSingleChoice, question.Payload{Options: []question.Option{
		{Key: "A", Text: "<p>Masjid</p>"}, {Key: "B", Text: "Sekolah", Correct: true},
	}}, question.AnswerKey{Choice: "B"})
	if got := printText(printHTML(t, q, false)); got != "1. Pilihan ganda Soal A. Masjid B. Sekolah" {
		t.Errorf("naskah PG: %q", got)
	}
}

// Naskah tanpa kunci tidak boleh berbeda ketika hanya kuncinya yang berbeda.
func TestPrintHidesKey(t *testing.T) {
	matrix := func(typ question.Type, a, b string, k question.AnswerKey) service.Question {
		return printSample(typ, question.Payload{Columns: []string{"K1", "K2"},
			Rows: []question.MatrixRow{{Label: "b1", Cells: []string{a, b}}}}, k)
	}
	for name, pair := range map[string][2]service.Question{
		"matriks centang": {
			matrix(question.TypeMatrixCheck, "1", "", question.AnswerKey{Checks: []bool{true, false}}),
			matrix(question.TypeMatrixCheck, "", "1", question.AnswerKey{Checks: []bool{false, true}}),
		},
		"matriks teks": {
			matrix(question.TypeMatrixText, "xRAHASIA", "y", question.AnswerKey{Cells: []string{"xRAHASIA", "y"}}),
			matrix(question.TypeMatrixText, "", "", question.AnswerKey{Cells: []string{"p", "q"}}),
		},
		"pernyataan": {
			printSample(question.TypeTrueFalseMulti, question.Payload{Statements: []question.Statement{{Text: "x", Key: "Benar"}}}, question.AnswerKey{Booleans: []bool{true}}),
			printSample(question.TypeTrueFalseMulti, question.Payload{Statements: []question.Statement{{Text: "x", Key: "Salah"}}}, question.AnswerKey{Booleans: []bool{false}}),
		},
		"rumpang": {
			printSample(question.TypeCloze, question.Payload{ClozeText: "Ibu kota [1]", Blanks: []question.Blank{{Text: "Jakarta"}}}, question.AnswerKey{Blanks: []string{"Jakarta"}}),
			printSample(question.TypeCloze, question.Payload{ClozeText: "Ibu kota [1]", Blanks: []question.Blank{{Text: "Bogor"}}}, question.AnswerKey{Blanks: []string{"Bogor"}}),
		},
	} {
		if a, b := printHTML(t, pair[0], false), printHTML(t, pair[1], false); a != b {
			t.Errorf("%s: naskah mengikuti kunci\n%s\n%s", name, printText(a), printText(b))
		}
	}
}

func TestPrintMatching(t *testing.T) {
	pairs := []question.Pair{{Left: "Senin", Right: "Monday"}, {Left: "Selasa", Right: "Tuesday"}, {Left: "Rabu", Right: "Wednesday"}}
	orders := map[string]bool{}
	for range 30 {
		q := printSample(question.TypeMatchingMany, question.Payload{Pairs: pairs, Distractors: []string{"Friday"}}, question.AnswerKey{Pairs: pairs})
		pq := printQuestionFrom(q, 1)
		letter, order := map[string]string{}, ""
		for _, o := range pq.Rights {
			letter[o.Text] = o.Key
			order += o.Text
		}
		orders[order] = true
		if len(letter) != 4 {
			t.Fatalf("pilihan %v, mau 4 termasuk pengecoh", pq.Rights)
		}
		want := "1 = " + letter["Monday"] + " (Monday); 2 = " + letter["Tuesday"] + " (Tuesday); 3 = " + letter["Wednesday"] + " (Wednesday)"
		if got := printKeyLine(q, pq); got != want {
			t.Fatalf("kunci %q, mau %q", got, want)
		}
		first, second := printHTML(t, q, false), printHTML(t, q, false)
		if first != second {
			t.Fatal("urutan pilihan berubah antar-cetakan")
		}
	}
	if len(orders) < 5 {
		t.Errorf("pilihan hanya punya %d urutan dari 30 soal", len(orders))
	}
}

func TestPrintOrderingNotKey(t *testing.T) {
	key := []string{"a", "b", "c"}
	for _, stored := range [][]string{{"a", "b", "c"}, {"c", "a", "b"}} {
		for range 40 {
			q := printSample(question.TypeOrdering, question.Payload{Items: stored}, question.AnswerKey{Order: key})
			got := printQuestionFrom(q, 1).Items
			if len(got) != 3 || slices.Equal(got, key) {
				t.Fatalf("tersimpan %v: tercetak %v", stored, got)
			}
		}
	}
}

func TestPrintCategorizeItems(t *testing.T) {
	q := printSample(question.TypeCategorize, question.Payload{Categories: []question.Category{
		{Name: "Air", Items: []string{"ikan", "paus"}}, {Name: "Darat", Items: []string{"sapi"}},
	}}, question.AnswerKey{Groups: []string{"Air", "Air", "Darat"}})
	pq := printQuestionFrom(q, 1)
	got := slices.Sorted(slices.Values(pq.Items))
	if !slices.Equal(got, []string{"ikan", "paus", "sapi"}) {
		t.Errorf("item tercetak %v", pq.Items)
	}
	if k := printKeyLine(q, pq); k != "ikan: Air; paus: Air; sapi: Darat" {
		t.Errorf("kunci %q", k)
	}
}

// Setiap tipe yang punya kunci harus terisi di lembar kunci.
func TestPrintKeyLines(t *testing.T) {
	opts := []question.Option{{Key: "A", Text: "x"}, {Key: "B", Text: "y"}}
	table := question.Payload{Columns: []string{"K1", "K2"}, Rows: []question.MatrixRow{{Label: "b1"}, {Label: "b2"}}}
	for _, c := range []struct {
		typ  question.Type
		p    question.Payload
		k    question.AnswerKey
		want string
	}{
		{question.TypeListening, question.Payload{Options: opts}, question.AnswerKey{Choice: "B"}, "B"},
		{question.TypeMultipleChoice, question.Payload{Options: opts}, question.AnswerKey{Choices: []string{"A", "B"}}, "A, B"},
		{question.TypeShortAnswer, question.Payload{}, question.AnswerKey{Texts: []string{"28", "dua puluh delapan"}}, "28 / dua puluh delapan"},
		{question.TypeAgreeDisagree, question.Payload{Statements: []question.Statement{{Text: "x"}}}, question.AnswerKey{Reference: "Setuju karena"}, "Setuju karena"},
		{question.TypeMatrixCheck, table, question.AnswerKey{Checks: []bool{true, true, false, false}}, "b1: K1, K2; b2: -"},
		{question.TypeMatrixText, table, question.AnswerKey{Cells: []string{"1", "2", "3", "4"}}, "b1: K1 = 1, K2 = 2; b2: K1 = 3, K2 = 4"},
	} {
		q := printSample(c.typ, c.p, c.k)
		if got := printKeyLine(q, printQuestionFrom(q, 1)); got != c.want {
			t.Errorf("%s: kunci %q, mau %q", c.typ, got, c.want)
		}
	}
}

// Soal lama dengan sisi kiri ganda tetap tercetak dan kuncinya tidak salah huruf.
func TestPrintDuplicateLefts(t *testing.T) {
	pairs := []question.Pair{{Left: "Buah", Right: "apel"}, {Left: "Buah", Right: "jeruk"}}
	q := printSample(question.TypeMatchingMany, question.Payload{Pairs: pairs}, question.AnswerKey{Pairs: pairs})
	if got := printKeyLine(q, printQuestionFrom(q, 1)); got != "Buah -> apel; Buah -> jeruk" {
		t.Errorf("kunci %q", got)
	}
}

func TestStripHTML(t *testing.T) {
	for in, want := range map[string]string{
		"<p>a <strong>b</strong></p>": "a b", "x < y": "x < y", "1<2 dan 3>2": "1<2 dan 3>2", "a<br/>b": "ab",
	} {
		if got := stripHTML(in); got != want {
			t.Errorf("stripHTML(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestPrintCloze(t *testing.T) {
	text, loose := printCloze("Ibu kota [1] dan {{ 2 }}, lihat [9]", 3)
	if text != "Ibu kota (1) .................... dan (2) ...................., lihat [9]" || !slices.Equal(loose, []int{3}) {
		t.Errorf("rumpang %q sisa %v", text, loose)
	}
}

func TestOptionLetter(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 52: "BA"} {
		if got := optionLetter(i); got != want {
			t.Errorf("huruf %d = %q, mau %q", i, got, want)
		}
	}
}
