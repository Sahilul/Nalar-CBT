// Package importer mengubah teks soal berformat Nalar menjadi soal siap simpan.
package importer

import (
	"fmt"
	"strconv"
	"strings"

	"nalar/internal/domain/question"
)

// Error adalah satu kesalahan pada baris tertentu.
type Error struct {
	Line    int
	Message string
}

// Error memenuhi antarmuka error.
func (e Error) Error() string {
	return fmt.Sprintf("baris %d: %s", e.Line, e.Message)
}

// Result adalah hasil parsing satu berkas teks.
type Result struct {
	Questions []question.Question
	Errors    []Error
}

// typeCodes memetakan kode import ke tipe soal.
var typeCodes = map[string]question.Type{
	"PG":  question.TypeSingleChoice,
	"ESY": question.TypeEssay,
	"LST": question.TypeListening,
	"PGX": question.TypeMultipleChoice,
	"JD":  question.TypeMatching,
	"SKT": question.TypeShortAnswer,
	"URT": question.TypeOrdering,
	"BNR": question.TypeTrueFalseMulti,
	"STJ": question.TypeAgreeDisagree,
	"JDX": question.TypeMatchingMany,
	"MTX": question.TypeMatrixText,
	"MCK": question.TypeMatrixCheck,
	"KLP": question.TypeCategorize,
	"RPG": question.TypeCloze,
	"PGC": question.TypeSingleChoice, // tipe lama, digabung ke PG
	"LBL": question.TypeImageLabel,
}

// TypeFromCode mengembalikan tipe soal dari kode import.
func TypeFromCode(code string) (question.Type, bool) {
	t, ok := typeCodes[strings.ToUpper(strings.TrimSpace(code))]
	return t, ok
}

// TypeCodes mengembalikan daftar kode tipe yang didukung, urut nomor tipe.
func TypeCodes() []string {
	out := make([]string, 0, len(typeCodes))
	for t := question.TypeSingleChoice; t <= question.TypeImageLabel; t++ {
		for code, ty := range typeCodes {
			if ty == t && code != "PGC" {
				out = append(out, code)
				break
			}
		}
	}
	return out
}

// block adalah satu blok soal mentah.
type block struct {
	startLine int
	number    string
	typeCode  string
	lines     []string
}

// Parse membaca teks berformat Nalar menjadi daftar soal.
func Parse(text string) Result {
	var res Result
	blocks := splitBlocks(text)
	for _, b := range blocks {
		q, errs := parseBlock(b)
		if len(errs) > 0 {
			res.Errors = append(res.Errors, errs...)
			continue
		}
		res.Questions = append(res.Questions, q)
	}
	return res
}

// splitBlocks memecah teks menjadi blok soal berdasarkan baris "S:".
func splitBlocks(text string) []block {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var blocks []block
	var cur *block
	for i, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToUpper(trimmed), "S:") {
			if cur != nil {
				blocks = append(blocks, *cur)
			}
			cur = &block{startLine: i + 1}
			rest := strings.TrimSpace(trimmed[2:])
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				cur.number = fields[0]
			}
			if len(fields) > 1 {
				cur.typeCode = fields[1]
			}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		cur.lines = append(cur.lines, line)
	}
	if cur != nil {
		blocks = append(blocks, *cur)
	}
	return blocks
}

// parseBlock mengubah satu blok menjadi soal.
func parseBlock(b block) (question.Question, []Error) {
	var errs []Error
	fail := func(line int, format string, args ...any) {
		errs = append(errs, Error{Line: line, Message: fmt.Sprintf(format, args...)})
	}
	t, ok := TypeFromCode(b.typeCode)
	if b.typeCode == "" {
		t, ok = question.TypeSingleChoice, true
	}
	if !ok {
		fail(b.startLine, "kode tipe %q tidak dikenal", b.typeCode)
		return question.Question{}, errs
	}
	p := &parser{typ: t, startLine: b.startLine, fail: fail}
	p.run(b.lines)
	if len(errs) > 0 {
		return question.Question{}, errs
	}
	q := p.build()
	if err := q.Validate(); err != nil {
		msg := strings.TrimPrefix(err.Error(), question.ErrInvalid.Error()+": ")
		fail(b.startLine, "%s", msg)
		return question.Question{}, errs
	}
	return q, nil
}

// parser mengumpulkan baris-baris satu blok.
type parser struct {
	typ       question.Type
	startLine int
	fail      func(line int, format string, args ...any)

	textLines  []string
	options    []question.Option
	pairs      []question.Pair
	distract   []string
	items      []string
	statements []question.Statement
	columns    []string
	rows       []question.MatrixRow
	categories []question.Category
	clozeText  string
	blanks     []question.Blank
	labels     []question.LabelPoint
	audioID    string
	maxPlay    int
	imageID    string

	answerLines []string
	reference   string
	absolute    bool
	caseSens    bool
	sequence    int32

	inAnswer bool
	curCat   int
	curOpt   int
}

// run membaca baris-baris blok.
func (p *parser) run(lines []string) {
	for i, raw := range lines {
		lineNo := p.startLine + i + 1
		line := strings.TrimSpace(raw)
		if line == "" {
			if !p.inAnswer && len(p.textLines) > 0 {
				p.textLines = append(p.textLines, "")
			}
			continue
		}
		key, value := splitMarker(line)
		switch key {
		case "JAWAB":
			p.inAnswer = true
			if value != "" {
				p.answerLines = append(p.answerLines, value)
			}
		case "RUJUKAN":
			p.reference = value
		case "MUTLAK":
			p.absolute = value == "1"
		case "PEKA":
			p.caseSens = value == "1"
		case "URUT":
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				p.fail(lineNo, "urutan %q bukan angka", value)
				continue
			}
			p.sequence = int32(n) //nolint:gosec // dibatasi ParseInt 32 bit
		case "AUDIO":
			p.audioID = value
		case "PLAY":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				p.fail(lineNo, "batas putar %q bukan angka", value)
				continue
			}
			p.maxPlay = n
		case "IMG":
			p.handleImage(value, lineNo)
		case "KIRI":
			p.pairs = append(p.pairs, question.Pair{Left: textHTML(value)})
		case "KANAN":
			if len(p.pairs) == 0 {
				p.fail(lineNo, "KANAN tanpa KIRI sebelumnya")
				continue
			}
			p.pairs[len(p.pairs)-1].Right = textHTML(value)
		case "PENCOH":
			p.distract = append(p.distract, textHTML(value))
		case "ITEM":
			p.handleItem(textHTML(value))
		case "PERNYATAAN":
			p.statements = append(p.statements, question.Statement{Text: textHTML(value)})
		case "KOLOM":
			p.columns = append(p.columns, textHTML(value))
		case "BARIS":
			p.handleRow(value, lineNo)
		case "KATEGORI":
			p.categories = append(p.categories, question.Category{Name: textHTML(value)})
			p.curCat = len(p.categories) - 1
		case "RUMPANG":
			p.clozeText = value
		case "BLANK":
			p.blanks = append(p.blanks, question.Blank{Index: len(p.blanks) + 1, Text: value})
		case "LABEL":
			p.handleLabel(value, lineNo)
		default:
			if p.inAnswer {
				p.answerLines = append(p.answerLines, line)
				continue
			}
			if isOptionLine(line) {
				p.handleOption(line, lineNo)
				continue
			}
			p.textLines = append(p.textLines, textHTML(line))
		}
	}
}

// handleImage menangani baris IMG.
func (p *parser) handleImage(value string, lineNo int) {
	// IMG setelah opsi PG/PGX menjadi gambar opsi itu (pengganti tipe PGC).
	if (p.typ == question.TypeSingleChoice || p.typ == question.TypeMultipleChoice) && len(p.options) > 0 {
		p.options[len(p.options)-1].Text += question.ImageHTML(value)
		return
	}
	if p.imageID != "" {
		p.fail(lineNo, "gambar soal sudah diisi")
		return
	}
	p.imageID = value
}

// handleItem menangani baris ITEM.
func (p *parser) handleItem(value string) {
	if p.typ == question.TypeCategorize {
		if len(p.categories) == 0 {
			p.categories = append(p.categories, question.Category{Name: "Kategori 1"})
			p.curCat = 0
		}
		p.categories[p.curCat].Items = append(p.categories[p.curCat].Items, value)
		return
	}
	p.items = append(p.items, value)
}

// handleRow menangani baris BARIS pada matrix.
func (p *parser) handleRow(value string, lineNo int) {
	parts := strings.Split(value, "|")
	if len(parts) < 2 {
		p.fail(lineNo, "baris matrix butuh label dan minimal satu sel")
		return
	}
	label := textHTML(strings.TrimSpace(parts[0]))
	cells := make([]string, 0, len(parts)-1)
	for _, c := range parts[1:] {
		cells = append(cells, strings.TrimSpace(c))
	}
	p.rows = append(p.rows, question.MatrixRow{Label: label, Cells: cells})
}

// handleLabel menangani baris LABEL pada label gambar.
func (p *parser) handleLabel(value string, lineNo int) {
	parts := strings.Split(value, "|")
	if len(parts) != 3 {
		p.fail(lineNo, "label butuh format kunci | x | y")
		return
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		p.fail(lineNo, "koordinat x %q bukan angka", parts[1])
		return
	}
	y, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err != nil {
		p.fail(lineNo, "koordinat y %q bukan angka", parts[2])
		return
	}
	p.labels = append(p.labels, question.LabelPoint{Key: strings.TrimSpace(parts[0]), X: x, Y: y})
}

// handleOption menangani baris opsi "A:) teks".
func (p *parser) handleOption(line string, lineNo int) {
	key, text := splitOption(line)
	if key == "" {
		p.fail(lineNo, "opsi tanpa kunci")
		return
	}
	p.options = append(p.options, question.Option{Key: key, Text: textHTML(text)})
	p.curOpt = len(p.options) - 1
}

// build menyusun soal dari hasil parsing.
func (p *parser) build() question.Question {
	q := question.Question{
		Type:          p.typ,
		AbsoluteEval:  p.absolute,
		CaseSensitive: p.caseSens,
	}
	q.Payload.Text = strings.TrimSpace(strings.Join(p.textLines, "\n"))
	q.Payload.Options = p.options
	q.Payload.Pairs = p.pairs
	q.Payload.Distractors = p.distract
	q.Payload.Items = p.items
	q.Payload.Statements = p.statements
	q.Payload.Columns = p.columns
	q.Payload.Rows = p.rows
	q.Payload.Categories = p.categories
	q.Payload.ClozeText = p.clozeText
	q.Payload.Blanks = p.blanks
	q.Payload.Labels = p.labels
	q.Payload.AudioID = p.audioID
	q.Payload.MaxPlay = p.maxPlay
	q.Payload.ImageID = p.imageID
	q.AnswerKey.Reference = p.reference
	p.buildAnswer(&q)
	return q
}

// buildAnswer mengisi kunci jawaban sesuai tipe.
func (p *parser) buildAnswer(q *question.Question) {
	lines := p.answerLines
	switch p.typ {
	case question.TypeSingleChoice, question.TypeListening:
		if len(lines) > 0 {
			q.AnswerKey.Choice = strings.TrimSpace(lines[0])
		}
	case question.TypeMultipleChoice:
		if len(lines) > 0 {
			for _, part := range strings.Split(lines[0], ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					q.AnswerKey.Choices = append(q.AnswerKey.Choices, part)
				}
			}
		}
	case question.TypeMatching, question.TypeMatchingMany:
		for _, line := range lines {
			left, right, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			q.AnswerKey.Pairs = append(q.AnswerKey.Pairs, question.Pair{
				Left:  textHTML(strings.TrimSpace(left)),
				Right: textHTML(strings.TrimSpace(right)),
			})
		}
	case question.TypeShortAnswer:
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" {
				q.AnswerKey.Texts = append(q.AnswerKey.Texts, line)
			}
		}
	case question.TypeOrdering:
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" {
				q.AnswerKey.Order = append(q.AnswerKey.Order, textHTML(line))
			}
		}
	case question.TypeTrueFalseMulti:
		for _, line := range lines {
			switch strings.ToUpper(strings.TrimSpace(line)) {
			case "B", "BENAR", "TRUE", "1":
				q.AnswerKey.Booleans = append(q.AnswerKey.Booleans, true)
			case "S", "SALAH", "FALSE", "0":
				q.AnswerKey.Booleans = append(q.AnswerKey.Booleans, false)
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
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" {
				q.AnswerKey.Groups = append(q.AnswerKey.Groups, textHTML(line))
			}
		}
	case question.TypeCloze:
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" {
				q.AnswerKey.Blanks = append(q.AnswerKey.Blanks, line)
			}
		}
	case question.TypeImageLabel:
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" {
				q.AnswerKey.Labels = append(q.AnswerKey.Labels, line)
			}
		}
	case question.TypeEssay, question.TypeAgreeDisagree:
		// Tipe manual: kunci berupa rujukan, tidak ada kunci otomatis.
	}
}

// htmlText meng-escape karakter markup. Isian format teks adalah teks
// polos, sedangkan soal disimpan sebagai HTML yang dirender peserta dengan
// innerHTML. Kunci yang dicocokkan lewat teks (pasangan, urutan, kelompok)
// di-escape dengan fungsi yang sama.
var htmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func textHTML(s string) string { return htmlText.Replace(s) }

// splitMarker memisahkan penanda dan nilainya.
func splitMarker(line string) (string, string) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", line
	}
	key := strings.ToUpper(strings.TrimSpace(line[:idx]))
	value := strings.TrimSpace(line[idx+1:])
	return key, value
}

// isOptionLine memeriksa apakah baris berupa opsi "A:) teks".
func isOptionLine(line string) bool {
	key, _ := splitOption(line)
	return key != ""
}

// splitOption memecah baris opsi menjadi kunci dan teks.
func splitOption(line string) (string, string) {
	idx := strings.Index(line, ":)")
	if idx <= 0 {
		return "", ""
	}
	key := strings.TrimSpace(line[:idx])
	if len(key) > 3 {
		return "", ""
	}
	for _, r := range key {
		if r < 'A' || r > 'Z' {
			if r < 'a' || r > 'z' {
				return "", ""
			}
		}
	}
	return strings.ToUpper(key), strings.TrimSpace(line[idx+2:])
}
