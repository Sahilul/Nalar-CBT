package server

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/domain/question"
	"nalar/internal/service"
	"nalar/internal/web"
)

func postQuestion(t *testing.T, f url.Values) (question.Question, *web.QuestionFormView) {
	t.Helper()
	var in service.QuestionInput
	var v *web.QuestionFormView
	app := fiber.New()
	app.Post("/", func(c *fiber.Ctx) error { in, v = questionInputFrom(c); return nil })
	r := httptest.NewRequest("POST", "/", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := app.Test(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return question.Question{Type: in.Type, Payload: in.Payload, AnswerKey: in.AnswerKey}, v
}

func optionForm(typ question.Type, n int) url.Values {
	f := url.Values{"question_type": {strconv.Itoa(int(typ))}, "text": {"soal"}, "option_count": {strconv.Itoa(n)}, "audio_id": {"a"}}
	for i := range n {
		f.Set(fmt.Sprintf("option_key_%d", i), string(rune('A'+i)))
		f.Set(fmt.Sprintf("option_text_%d", i), "teks")
	}
	return f
}

// PG dan Listening hanya punya satu kunci (radio), PG kompleks boleh banyak.
func TestQuestionFormKeys(t *testing.T) {
	for _, typ := range []question.Type{question.TypeSingleChoice, question.TypeListening} {
		f := optionForm(typ, 4)
		f.Set("option_correct", "2")
		f.Set("option_correct_0", "1")
		q, v := postQuestion(t, f)
		if q.AnswerKey.Choice != "C" || len(q.AnswerKey.Choices) != 0 {
			t.Errorf("tipe %d: kunci = %+v, mau C", typ, q.AnswerKey)
		}
		for i, o := range v.Options {
			if o.Correct != (i == 2) {
				t.Errorf("tipe %d: opsi %s tampil benar=%v", typ, o.Key, o.Correct)
			}
		}
	}
	f := optionForm(question.TypeMultipleChoice, 4)
	f.Set("option_correct_0", "1")
	f.Set("option_correct_2", "1")
	if q, _ := postQuestion(t, f); !reflect.DeepEqual(q.AnswerKey.Choices, []string{"A", "C"}) {
		t.Errorf("PG kompleks: kunci = %v, mau A dan C", q.AnswerKey.Choices)
	}
}

func matrixForm(typ question.Type, v *web.QuestionFormView) url.Values {
	f := url.Values{"question_type": {strconv.Itoa(int(typ))}, "text": {v.Text},
		"column_count": {strconv.Itoa(len(v.Columns))}, "row_count": {strconv.Itoa(len(v.Rows))}}
	for i, c := range v.Columns {
		f.Set(fmt.Sprintf("column_%d", i), c)
	}
	for i, r := range v.Rows {
		f.Set(fmt.Sprintf("row_label_%d", i), r.Label)
		for j, c := range r.Cells {
			// Kotak centang yang kosong tidak ikut terkirim.
			if c != "" {
				f.Set(fmt.Sprintf("row_cell_%d_%d", i, j), c)
			}
		}
	}
	return f
}

// Matriks hasil impor Word menyimpan kunci hanya di AnswerKey; membuka dan
// menyimpannya lagi di editor tidak boleh mengubah kunci.
func TestQuestionFormMatrixReopen(t *testing.T) {
	rows := []question.MatrixRow{{Label: "Besi", Cells: []string{"", ""}}, {Label: "Kayu", Cells: []string{"", ""}}}
	for typ, key := range map[question.Type]question.AnswerKey{
		question.TypeMatrixCheck: {Checks: []bool{true, false, false, true}},
		question.TypeMatrixText:  {Cells: []string{"a", "b", "c", "d"}},
	} {
		q := &service.Question{Type: typ, Payload: question.Payload{Text: "x", Columns: []string{"Logam", "Non"}, Rows: rows}, AnswerKey: key}
		got, _ := postQuestion(t, matrixForm(typ, questionViewFromService(q, "b")))
		if !reflect.DeepEqual(got.AnswerKey, key) {
			t.Errorf("tipe %d: kunci = %+v, mau %+v", typ, got.AnswerKey, key)
		}
		if err := got.Validate(); err != nil {
			t.Errorf("tipe %d: %v", typ, err)
		}
	}
}

// Item yang tersimpan dengan urutan lain dari kuncinya tampil menurut kunci,
// jadi menyimpan ulang tidak mengganti kunci.
func TestQuestionFormOrderingReopen(t *testing.T) {
	key := []string{"satu", "dua", "tiga"}
	v := questionViewFromService(&service.Question{Type: question.TypeOrdering,
		Payload: question.Payload{Text: "x", Items: []string{"tiga", "satu", "dua"}}, AnswerKey: question.AnswerKey{Order: key}}, "b")
	f := url.Values{"question_type": {"7"}, "text": {"x"}, "item_count": {"3"}}
	for i, it := range v.Items {
		f.Set(fmt.Sprintf("item_text_%d", i), it.Text)
	}
	if got, _ := postQuestion(t, f); !reflect.DeepEqual(got.AnswerKey.Order, key) {
		t.Fatalf("kunci = %v, mau %v", got.AnswerKey.Order, key)
	}
}

// Kolom kosong di tengah dilewati bersama selnya, tidak menggeser kunci.
func TestQuestionFormMatrixBlankColumn(t *testing.T) {
	got, _ := postQuestion(t, url.Values{"question_type": {"12"}, "text": {"x"},
		"column_count": {"3"}, "column_0": {""}, "column_1": {"Benar"}, "column_2": {"Salah"},
		"row_count": {"1"}, "row_label_0": {"p"}, "row_cell_0_1": {"1"}})
	if len(got.Payload.Columns) != 2 || !reflect.DeepEqual(got.AnswerKey.Checks, []bool{true, false}) {
		t.Fatalf("kolom %v kunci %v", got.Payload.Columns, got.AnswerKey.Checks)
	}
}

func TestRoomAddMessage(t *testing.T) {
	got := roomAddMessage(service.RoomAddResult{Added: 3, Moved: 1, Missing: []string{"X1", "X2"}})
	if want := "Peserta ditambahkan: 3 (1 dipindah dari ruang lain), tidak ditemukan: X1, X2"; got != want {
		t.Fatalf("pesan = %q", got)
	}
}
