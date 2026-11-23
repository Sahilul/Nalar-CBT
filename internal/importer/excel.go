package importer

import (
	"fmt"
	"strconv"
	"strings"

	"nalar/internal/domain/question"
	"nalar/internal/excel"
)

// ExcelColumns adalah kolom template import soal Excel.
func ExcelColumns() []excel.Column {
	cols := []excel.Column{
		{Key: "no", Header: "no", Width: 6, Required: true, Example: "1"},
		{Key: "tipe", Header: "tipe", Width: 8, Required: true, Example: "PG"},
		{Key: "soal", Header: "soal", Width: 50, Required: true, Example: "Ibu kota Indonesia adalah ..."},
	}
	for _, k := range []string{"a", "b", "c", "d", "e", "f"} {
		example := ""
		switch k {
		case "a":
			example = "Jakarta"
		case "b":
			example = "Bandung"
		case "c":
			example = "Surabaya"
		case "d":
			example = "Medan"
		}
		cols = append(cols, excel.Column{
			Key:     "opsi_" + k,
			Header:  "opsi_" + k,
			Width:   24,
			Example: example,
		})
	}
	for _, k := range []string{"a", "b", "c", "d", "e", "f"} {
		cols = append(cols, excel.Column{
			Key:     "media_" + k,
			Header:  "media_" + k,
			Width:   38,
			Example: "",
		})
	}
	cols = append(cols,
		excel.Column{Key: "jawab", Header: "jawab", Width: 30, Required: true, Example: "A"},
		excel.Column{Key: "audio", Header: "audio", Width: 38, Example: ""},
		excel.Column{Key: "play", Header: "play", Width: 8, Example: "0"},
		excel.Column{Key: "mutlak", Header: "mutlak", Width: 8, Example: "0"},
		excel.Column{Key: "peka", Header: "peka", Width: 8, Example: "0"},
		excel.Column{Key: "urutan", Header: "urutan", Width: 8, Example: "0"},
	)
	return cols
}

// ExcelTemplate membuat file template import soal.
func ExcelTemplate() ([]byte, error) {
	return excel.Template("Soal", ExcelColumns())
}

// ParseExcel membaca berkas Excel menjadi daftar soal.
func ParseExcel(data []byte) Result {
	rep, err := excel.ParseBytes(data, ExcelColumns())
	if err != nil {
		return Result{Errors: []Error{{Line: 0, Message: err.Error()}}}
	}
	res := Result{Errors: make([]Error, 0, len(rep.Errors))}
	for _, e := range rep.Errors {
		res.Errors = append(res.Errors, Error{Line: e.Row, Message: e.Message})
	}
	for _, row := range rep.Rows {
		q, errs := questionFromRow(row)
		if len(errs) > 0 {
			res.Errors = append(res.Errors, errs...)
			continue
		}
		res.Questions = append(res.Questions, q)
	}
	return res
}

// questionFromRow mengubah satu baris Excel menjadi soal.
func questionFromRow(row excel.Row) (question.Question, []Error) {
	var errs []Error
	fail := func(format string, args ...any) {
		errs = append(errs, Error{Line: row.Number, Message: fmt.Sprintf(format, args...)})
	}
	code := strings.TrimSpace(row.Get("tipe"))
	t, ok := TypeFromCode(code)
	if !ok {
		fail("kode tipe %q tidak dikenal", code)
		return question.Question{}, errs
	}
	q := question.Question{Type: t}
	q.Payload.Text = strings.TrimSpace(row.Get("soal"))
	q.Payload.AudioID = strings.TrimSpace(row.Get("audio"))
	q.Payload.ImageID = strings.TrimSpace(row.Get("media_a"))
	q.AbsoluteEval = row.Get("mutlak") == "1"
	q.CaseSensitive = row.Get("peka") == "1"
	if v := strings.TrimSpace(row.Get("play")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail("batas putar %q bukan angka", v)
			return question.Question{}, errs
		}
		q.Payload.MaxPlay = n
	}
	if v := strings.TrimSpace(row.Get("urutan")); v != "" {
		if _, err := strconv.ParseInt(v, 10, 32); err != nil {
			fail("urutan %q bukan angka", v)
			return question.Question{}, errs
		}
	}
	for _, k := range []string{"a", "b", "c", "d", "e", "f"} {
		text := strings.TrimSpace(row.Get("opsi_" + k))
		if text == "" {
			continue
		}
		q.Payload.Options = append(q.Payload.Options, question.Option{
			Key:     strings.ToUpper(k),
			Text:    text,
			MediaID: strings.TrimSpace(row.Get("media_" + k)),
		})
	}
	answer := strings.TrimSpace(row.Get("jawab"))
	if err := applyExcelAnswer(&q, answer); err != nil {
		fail("%s", err.Error())
		return question.Question{}, errs
	}
	applyExcelStructure(&q)
	if err := q.Validate(); err != nil {
		msg := strings.TrimPrefix(err.Error(), question.ErrInvalid.Error()+": ")
		fail("%s", msg)
		return question.Question{}, errs
	}
	return q, nil
}

// applyExcelAnswer mengisi kunci jawaban dari kolom jawab.
func applyExcelAnswer(q *question.Question, answer string) error {
	lines := splitAnswerLines(answer)
	switch q.Type {
	case question.TypeSingleChoice, question.TypeListening, question.TypeImageChoice:
		if len(lines) == 0 {
			return fmt.Errorf("kunci jawaban wajib diisi")
		}
		q.AnswerKey.Choice = strings.ToUpper(lines[0])
	case question.TypeMultipleChoice:
		if len(lines) == 0 {
			return fmt.Errorf("kunci jawaban wajib diisi")
		}
		for _, part := range strings.Split(lines[0], ",") {
			if part = strings.TrimSpace(part); part != "" {
				q.AnswerKey.Choices = append(q.AnswerKey.Choices, strings.ToUpper(part))
			}
		}
	case question.TypeEssay, question.TypeAgreeDisagree:
		q.AnswerKey.Reference = answer
	case question.TypeMatching, question.TypeMatchingMany:
		for _, line := range lines {
			left, right, ok := strings.Cut(line, "=")
			if !ok {
				return fmt.Errorf("pasangan %q butuh format kiri = kanan", line)
			}
			q.AnswerKey.Pairs = append(q.AnswerKey.Pairs, question.Pair{
				Left:  strings.TrimSpace(left),
				Right: strings.TrimSpace(right),
			})
		}
	case question.TypeShortAnswer:
		q.AnswerKey.Texts = lines
	case question.TypeOrdering:
		q.AnswerKey.Order = lines
	case question.TypeTrueFalseMulti:
		for _, line := range lines {
			switch strings.ToUpper(line) {
			case "B", "BENAR", "TRUE", "1":
				q.AnswerKey.Booleans = append(q.AnswerKey.Booleans, true)
			case "S", "SALAH", "FALSE", "0":
				q.AnswerKey.Booleans = append(q.AnswerKey.Booleans, false)
			default:
				return fmt.Errorf("nilai benar/salah %q tidak dikenal", line)
			}
		}
	case question.TypeMatrixText:
		for _, line := range lines {
			for _, cell := range strings.Split(line, "|") {
				q.AnswerKey.Cells = append(q.AnswerKey.Cells, strings.TrimSpace(cell))
			}
		}
	case question.TypeMatrixCheck:
		for _, line := range lines {
			for _, cell := range strings.Split(line, "|") {
				cell = strings.TrimSpace(cell)
				q.AnswerKey.Checks = append(q.AnswerKey.Checks, cell == "1" || strings.EqualFold(cell, "true"))
			}
		}
	case question.TypeCategorize:
		q.AnswerKey.Groups = lines
	case question.TypeCloze:
		q.AnswerKey.Blanks = lines
	case question.TypeImageLabel:
		q.AnswerKey.Labels = lines
	}
	return nil
}

// splitAnswerLines memecah kolom jawab menjadi baris.
func splitAnswerLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(s, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// applyExcelStructure melengkapi payload dari kunci jawaban bila kolom opsi
// tidak dipakai (menjodohkan, benar/salah, mengurutkan, mengelompokkan).
func applyExcelStructure(q *question.Question) {
	switch q.Type {
	case question.TypeMatching, question.TypeMatchingMany:
		if len(q.Payload.Pairs) == 0 {
			for _, p := range q.AnswerKey.Pairs {
				q.Payload.Pairs = append(q.Payload.Pairs, question.Pair{Left: p.Left, Right: p.Right})
			}
		}
	case question.TypeTrueFalseMulti, question.TypeAgreeDisagree:
		if len(q.Payload.Statements) == 0 {
			for i := range q.AnswerKey.Booleans {
				q.Payload.Statements = append(q.Payload.Statements, question.Statement{
					Text: fmt.Sprintf("Pernyataan %d", i+1),
				})
			}
		}
	case question.TypeOrdering:
		if len(q.Payload.Items) == 0 {
			q.Payload.Items = append(q.Payload.Items, q.AnswerKey.Order...)
		}
	case question.TypeCategorize:
		if len(q.Payload.Categories) == 0 && len(q.AnswerKey.Groups) > 0 {
			seen := make(map[string]int)
			for _, g := range q.AnswerKey.Groups {
				if _, ok := seen[g]; !ok {
					seen[g] = len(q.Payload.Categories)
					q.Payload.Categories = append(q.Payload.Categories, question.Category{Name: g})
				}
			}
			for i, g := range q.AnswerKey.Groups {
				idx := seen[g]
				q.Payload.Categories[idx].Items = append(
					q.Payload.Categories[idx].Items,
					fmt.Sprintf("Item %d", i+1),
				)
			}
		}
	}
}
