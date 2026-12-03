package importer

import (
	"testing"

	"nalar/internal/domain/question"
	"nalar/internal/excel"
)

func TestExcelTemplateAndParse(t *testing.T) {
	data, err := ExcelTemplate()
	if err != nil {
		t.Fatalf("template: %v", err)
	}
	rep, err := excel.ParseBytes(data, ExcelColumns())
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	// Baris contoh di templat tidak ikut diimpor bila belum diubah.
	if len(rep.Rows) != 0 {
		t.Fatalf("baris contoh ikut terbaca: %d baris, ingin 0", len(rep.Rows))
	}
}

func TestParseExcelSingleChoice(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "PG", "Ibu kota Indonesia?", "Jakarta", "Bandung", "", "", "", "", "", "", "", "", "", "", "A", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions) != 1 {
		t.Fatalf("soal = %d", len(res.Questions))
	}
	q := res.Questions[0]
	if q.Type != question.TypeSingleChoice || q.AnswerKey.Choice != "A" {
		t.Fatalf("tipe=%v kunci=%q", q.Type, q.AnswerKey.Choice)
	}
	if len(q.Payload.Options) != 2 {
		t.Fatalf("opsi = %d", len(q.Payload.Options))
	}
}

func TestParseExcelMultipleChoice(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "PGX", "Bilangan prima?", "2", "4", "5", "", "", "", "", "", "", "", "", "", "A,C", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions[0].AnswerKey.Choices) != 2 {
		t.Fatalf("kunci = %v", res.Questions[0].AnswerKey.Choices)
	}
}

func TestParseExcelEssay(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "ESY", "Jelaskan fotosintesis.", "", "", "", "", "", "", "", "", "", "", "", "", "Mengubah cahaya", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if res.Questions[0].AnswerKey.Reference == "" {
		t.Fatal("rujukan kosong")
	}
}

func TestParseExcelMatching(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "JD", "Jodohkan.", "", "", "", "", "", "", "", "", "", "", "", "", "Indonesia = Jakarta;Jepang = Tokyo", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions[0].AnswerKey.Pairs) != 2 {
		t.Fatalf("pasangan = %v", res.Questions[0].AnswerKey.Pairs)
	}
}

func TestParseExcelTrueFalse(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "BNR", "Benar atau salah.", "", "", "", "", "", "", "", "", "", "", "", "", "B;S", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions[0].AnswerKey.Booleans) != 2 {
		t.Fatalf("kunci = %v", res.Questions[0].AnswerKey.Booleans)
	}
}

func TestParseExcelUnknownType(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "ZZZ", "Soal.", "", "", "", "", "", "", "", "", "", "", "", "", "A", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error tipe")
	}
}

func TestParseExcelMissingAnswer(t *testing.T) {
	data := buildExcel(t, [][]string{
		{"1", "PG", "Soal.", "Satu", "Dua", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", ""},
	})
	res := ParseExcel(data)
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error kunci kosong")
	}
}

func TestParseExcelInvalidData(t *testing.T) {
	res := ParseExcel([]byte("bukan excel"))
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error berkas")
	}
}

// buildExcel membuat berkas Excel dari baris data.
func buildExcel(t *testing.T, rows [][]string) []byte {
	t.Helper()
	headers := make([]string, 0, len(ExcelColumns()))
	for _, c := range ExcelColumns() {
		headers = append(headers, c.Header)
	}
	data, err := excel.Export("Soal", headers, rows)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	return data
}
