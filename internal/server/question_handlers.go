package server

import (
	"errors"
	"fmt"
	"html"
	"nalar/internal/paths"
	"regexp"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/domain/question"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerQuestionRoutes(admin fiber.Router) {
	g := admin.Group("/banksoal/:id/soal", authmw.RequirePerm("soal.view"))
	g.Get("/", a.handleQuestionFill)
	g.Post("/isi", a.handleQuestionFillSave)
	g.Get("/baru", authmw.RequirePerm("soal.create"), a.handleQuestionNewRedirect)
	g.Get("/:qid/edit", authmw.RequirePerm("soal.update"), a.handleQuestionEditRedirect)
	g.Get("/:qid/preview", a.handleQuestionPreview)
	g.Post("/hapus", authmw.RequirePerm("soal.delete"), a.handleQuestionDelete)
}

// handleQuestionNewRedirect mengarahkan tautan lama /baru ke nomor kosong pertama.
func (a *App) handleQuestionNewRedirect(c *fiber.Ctx) error {
	return c.Redirect(paths.Admin+"/banksoal/"+c.Params("id")+"/soal", fiber.StatusSeeOther)
}

func (a *App) handleQuestionDelete(c *fiber.Ctx) error {
	n, _ := strconv.Atoi(c.FormValue("n"))
	if n < 1 {
		n = 1
	}
	bank, err := a.bankFor(c, service.BankWrite)
	if err != nil {
		if bank == nil {
			return bankPageErr(err)
		}
		return c.Redirect(fillURL(bank.ID, n, "err", bankErrMsg(err)), fiber.StatusSeeOther)
	}
	bankID := bank.ID
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(fillURL(bankID, n, "err", "Tidak ada soal dipilih"), fiber.StatusSeeOther)
	}
	if err := a.questions.Delete(c.UserContext(), bankID, ids); err != nil {
		return c.Redirect(fillURL(bankID, n, "err", questionErrMsg(err)), fiber.StatusSeeOther)
	}
	a.invalidatePaket(c, bankID)
	a.audit(c, "question.delete", "", map[string]any{"bank": bankID.String(), "count": len(ids)})
	return c.Redirect(fillURL(bankID, n, "ok", "Soal nomor "+strconv.Itoa(n)+" dihapus"), fiber.StatusSeeOther)
}

// fillQuestionFormDefaults mengisi baris kosong untuk setiap tipe soal agar
// blok isian tetap tersedia saat admin mengganti tipe di form.
func fillQuestionFormDefaults(q *web.QuestionFormView) {
	if len(q.Options) == 0 {
		q.Options = []web.QuestionOptionView{{Key: "A"}, {Key: "B"}, {Key: "C"}, {Key: "D"}}
	}
	if len(q.Statements) == 0 {
		q.Statements = []web.QuestionStatementView{{Value: "true"}, {Value: "true"}, {Value: "true"}}
	}
	if len(q.Texts) == 0 {
		q.Texts = []string{"", ""}
	}
	if len(q.Pairs) == 0 {
		q.Pairs = []web.QuestionPairView{{}, {}, {}}
	}
	if len(q.Distractors) == 0 {
		q.Distractors = []string{"", ""}
	}
	if len(q.Items) == 0 {
		q.Items = []web.QuestionItemView{{}, {}, {}}
	}
	if len(q.Columns) == 0 {
		q.Columns = []string{"", ""}
	}
	if len(q.Rows) == 0 {
		q.Rows = []web.QuestionMatrixRowView{{Cells: make([]string, len(q.Columns))}, {Cells: make([]string, len(q.Columns))}}
	}
	if len(q.Categories) == 0 {
		q.Categories = []web.QuestionCategoryView{{}, {}}
	}
	if len(q.Blanks) == 0 {
		q.Blanks = []web.QuestionBlankView{{Index: 1}, {Index: 2}}
	}
	if len(q.Labels) == 0 {
		q.Labels = []web.QuestionLabelView{{}, {}}
	}
}

// questionInputFrom membaca form soal menjadi QuestionInput dan view untuk render ulang.
func questionInputFrom(c *fiber.Ctx) (service.QuestionInput, *web.QuestionFormView) {
	typeCode, _ := strconv.ParseInt(c.FormValue("question_type"), 10, 16)
	t := question.Type(typeCode) //nolint:gosec // dibatasi ParseInt 16 bit
	if !t.Valid() {
		t = question.TypeSingleChoice
	}
	seq, _ := strconv.ParseInt(c.FormValue("sequence"), 10, 32)
	in := service.QuestionInput{
		Type:          t,
		AbsoluteEval:  c.FormValue("absolute_eval") == "1",
		CaseSensitive: c.FormValue("case_sensitive") == "1",
		Sequence:      int32(seq), //nolint:gosec // dibatasi ParseInt 32 bit
	}
	in.Payload.Text = normalizeRichHTML(c.FormValue("text"))
	view := &web.QuestionFormView{
		Type:          int16(t),
		TypeName:      t.String(),
		Text:          in.Payload.Text,
		AbsoluteEval:  in.AbsoluteEval,
		CaseSensitive: in.CaseSensitive,
		Sequence:      in.Sequence,
	}
	switch t {
	case question.TypeSingleChoice, question.TypeMultipleChoice, question.TypeListening:
		count, _ := strconv.Atoi(c.FormValue("option_count"))
		for i := 0; i < count; i++ {
			key := strings.TrimSpace(c.FormValue(fmt.Sprintf("option_key_%d", i)))
			text := normalizeRichHTML(c.FormValue(fmt.Sprintf("option_text_%d", i)))
			correct := c.FormValue(fmt.Sprintf("option_correct_%d", i)) == "1"
			if t != question.TypeMultipleChoice {
				correct = c.FormValue("option_correct") == strconv.Itoa(i)
			}
			if key == "" && text == "" {
				continue
			}
			if key == "" {
				key = optionKeyFor(i)
			}
			in.Payload.Options = append(in.Payload.Options, question.Option{Key: key, Text: text})
			view.Options = append(view.Options, web.QuestionOptionView{Key: key, Text: text, Correct: correct})
			if correct {
				if t == question.TypeMultipleChoice {
					in.AnswerKey.Choices = append(in.AnswerKey.Choices, key)
				} else {
					in.AnswerKey.Choice = key
				}
			}
		}
		if t == question.TypeListening {
			in.Payload.AudioID = strings.TrimSpace(c.FormValue("audio_id"))
			maxPlay, _ := strconv.Atoi(c.FormValue("max_play"))
			if maxPlay < 0 {
				maxPlay = 0
			}
			in.Payload.MaxPlay = maxPlay
			view.AudioID = in.Payload.AudioID
			view.MaxPlay = maxPlay
		}
	case question.TypeEssay:
		in.AnswerKey.Reference = strings.TrimSpace(c.FormValue("reference"))
		view.Reference = in.AnswerKey.Reference
		in.AnswerKey.Rubric = strings.TrimSpace(c.FormValue("rubric"))
		view.Rubric = in.AnswerKey.Rubric
	case question.TypeShortAnswer:
		count, _ := strconv.Atoi(c.FormValue("text_count"))
		for i := 0; i < count; i++ {
			text := strings.TrimSpace(c.FormValue(fmt.Sprintf("text_key_%d", i)))
			if text == "" {
				continue
			}
			in.AnswerKey.Texts = append(in.AnswerKey.Texts, text)
			view.Texts = append(view.Texts, text)
		}
	case question.TypeMatching, question.TypeMatchingMany:
		count, _ := strconv.Atoi(c.FormValue("pair_count"))
		for i := 0; i < count; i++ {
			left := normalizeRichHTML(c.FormValue(fmt.Sprintf("pair_left_%d", i)))
			right := normalizeRichHTML(c.FormValue(fmt.Sprintf("pair_right_%d", i)))
			if left == "" && right == "" {
				continue
			}
			in.Payload.Pairs = append(in.Payload.Pairs, question.Pair{Left: left, Right: right})
			in.AnswerKey.Pairs = append(in.AnswerKey.Pairs, question.Pair{Left: left, Right: right})
			view.Pairs = append(view.Pairs, web.QuestionPairView{Left: left, Right: right})
		}
		if t == question.TypeMatchingMany {
			dcount, _ := strconv.Atoi(c.FormValue("distractor_count"))
			for i := 0; i < dcount; i++ {
				d := normalizeRichHTML(c.FormValue(fmt.Sprintf("distractor_%d", i)))
				if d == "" {
					continue
				}
				in.Payload.Distractors = append(in.Payload.Distractors, d)
				view.Distractors = append(view.Distractors, d)
			}
		}
	case question.TypeOrdering:
		count, _ := strconv.Atoi(c.FormValue("item_count"))
		for i := 0; i < count; i++ {
			text := normalizeRichHTML(c.FormValue(fmt.Sprintf("item_text_%d", i)))
			if text == "" {
				continue
			}
			in.Payload.Items = append(in.Payload.Items, text)
			in.AnswerKey.Order = append(in.AnswerKey.Order, text)
			view.Items = append(view.Items, web.QuestionItemView{Text: text})
		}
	case question.TypeTrueFalseMulti:
		count, _ := strconv.Atoi(c.FormValue("statement_count"))
		for i := 0; i < count; i++ {
			text := normalizeRichHTML(c.FormValue(fmt.Sprintf("statement_text_%d", i)))
			if text == "" {
				continue
			}
			val := c.FormValue(fmt.Sprintf("statement_value_%d", i)) == "true"
			in.Payload.Statements = append(in.Payload.Statements, question.Statement{Text: text})
			in.AnswerKey.Booleans = append(in.AnswerKey.Booleans, val)
			view.Statements = append(view.Statements, web.QuestionStatementView{Text: text, Value: strconv.FormatBool(val)})
		}
	case question.TypeAgreeDisagree:
		count, _ := strconv.Atoi(c.FormValue("statement_count"))
		for i := 0; i < count; i++ {
			text := normalizeRichHTML(c.FormValue(fmt.Sprintf("statement_text_%d", i)))
			if text == "" {
				continue
			}
			in.Payload.Statements = append(in.Payload.Statements, question.Statement{Text: text})
			view.Statements = append(view.Statements, web.QuestionStatementView{Text: text})
		}
		in.AnswerKey.Reference = strings.TrimSpace(c.FormValue("reference"))
		view.Reference = in.AnswerKey.Reference
		in.AnswerKey.Rubric = strings.TrimSpace(c.FormValue("rubric"))
		view.Rubric = in.AnswerKey.Rubric
	case question.TypeMatrixText, question.TypeMatrixCheck:
		ccount, _ := strconv.Atoi(c.FormValue("column_count"))
		var colIdx []int // nomor kolom di form; kolom kosong dilewati bersama selnya
		for i := 0; i < ccount; i++ {
			col := normalizeRichHTML(c.FormValue(fmt.Sprintf("column_%d", i)))
			if col == "" {
				continue
			}
			in.Payload.Columns = append(in.Payload.Columns, col)
			view.Columns = append(view.Columns, col)
			colIdx = append(colIdx, i)
		}
		rcount, _ := strconv.Atoi(c.FormValue("row_count"))
		for i := 0; i < rcount; i++ {
			label := normalizeRichHTML(c.FormValue(fmt.Sprintf("row_label_%d", i)))
			if label == "" {
				continue
			}
			cells := make([]string, 0, len(in.Payload.Columns))
			for _, j := range colIdx {
				cells = append(cells, strings.TrimSpace(c.FormValue(fmt.Sprintf("row_cell_%d_%d", i, j))))
			}
			in.Payload.Rows = append(in.Payload.Rows, question.MatrixRow{Label: label, Cells: cells})
			if t == question.TypeMatrixCheck {
				for _, cell := range cells {
					in.AnswerKey.Checks = append(in.AnswerKey.Checks, cell == "1")
				}
			} else {
				in.AnswerKey.Cells = append(in.AnswerKey.Cells, cells...)
			}
			view.Rows = append(view.Rows, web.QuestionMatrixRowView{Label: label, Cells: cells})
		}
	case question.TypeCategorize:
		count, _ := strconv.Atoi(c.FormValue("category_count"))
		for i := 0; i < count; i++ {
			name := normalizeRichHTML(c.FormValue(fmt.Sprintf("category_name_%d", i)))
			if name == "" {
				continue
			}
			items := make([]string, 0)
			if raw := c.FormValue(fmt.Sprintf("category_items_%d", i)); raw != "" {
				items = splitLines(raw)
			}
			icount, _ := strconv.Atoi(c.FormValue(fmt.Sprintf("category_item_count_%d", i)))
			for j := 0; j < icount; j++ {
				if it := normalizeRichHTML(c.FormValue(fmt.Sprintf("category_item_%d_%d", i, j))); it != "" {
					items = append(items, it)
				}
			}
			in.Payload.Categories = append(in.Payload.Categories, question.Category{Name: name, Items: items})
			for range items {
				in.AnswerKey.Groups = append(in.AnswerKey.Groups, name)
			}
			view.Categories = append(view.Categories, web.QuestionCategoryView{Name: name, Items: items})
		}
	case question.TypeCloze:
		in.Payload.ClozeText = strings.TrimSpace(c.FormValue("cloze_text"))
		view.ClozeText = in.Payload.ClozeText
		count, _ := strconv.Atoi(c.FormValue("blank_count"))
		for i := 0; i < count; i++ {
			text := strings.TrimSpace(c.FormValue(fmt.Sprintf("blank_%d", i)))
			if text == "" {
				continue
			}
			in.Payload.Blanks = append(in.Payload.Blanks, question.Blank{Index: len(in.Payload.Blanks) + 1, Text: text})
			in.AnswerKey.Blanks = append(in.AnswerKey.Blanks, text)
			view.Blanks = append(view.Blanks, web.QuestionBlankView{Index: len(view.Blanks) + 1, Text: text})
		}
	case question.TypeImageLabel:
		in.Payload.ImageID = strings.TrimSpace(c.FormValue("image_id"))
		view.ImageID = in.Payload.ImageID
		count, _ := strconv.Atoi(c.FormValue("label_count"))
		for i := 0; i < count; i++ {
			key := strings.TrimSpace(c.FormValue(fmt.Sprintf("label_key_%d", i)))
			if key == "" {
				continue
			}
			x, _ := strconv.ParseFloat(strings.TrimSpace(c.FormValue(fmt.Sprintf("label_x_%d", i))), 64)
			y, _ := strconv.ParseFloat(strings.TrimSpace(c.FormValue(fmt.Sprintf("label_y_%d", i))), 64)
			in.Payload.Labels = append(in.Payload.Labels, question.LabelPoint{Key: key, X: x, Y: y})
			in.AnswerKey.Labels = append(in.AnswerKey.Labels, key)
			view.Labels = append(view.Labels, web.QuestionLabelView{Key: key, X: strconv.FormatFloat(x, 'f', -1, 64), Y: strconv.FormatFloat(y, 'f', -1, 64)})
		}
	}
	return in, view
}

func questionViewFromService(q *service.Question, bankName string) *web.QuestionFormView {
	v := &web.QuestionFormView{
		ID:            q.ID.String(),
		BankID:        q.BankID.String(),
		BankName:      bankName,
		Type:          int16(q.Type),
		TypeName:      q.Type.String(),
		Text:          q.Payload.Text,
		AbsoluteEval:  q.AbsoluteEval,
		CaseSensitive: q.CaseSensitive,
		Sequence:      q.Sequence,
		Reference:     q.AnswerKey.Reference,
		Rubric:        q.AnswerKey.Rubric,
	}
	switch q.Type {
	case question.TypeSingleChoice, question.TypeListening:
		for _, o := range q.Payload.Options {
			v.Options = append(v.Options, web.QuestionOptionView{Key: o.Key, Text: o.Text, Correct: o.Key == q.AnswerKey.Choice})
		}
		if q.Type == question.TypeListening {
			v.AudioID = q.Payload.AudioID
			v.MaxPlay = q.Payload.MaxPlay
		}
	case question.TypeMultipleChoice:
		correct := make(map[string]bool, len(q.AnswerKey.Choices))
		for _, k := range q.AnswerKey.Choices {
			correct[k] = true
		}
		for _, o := range q.Payload.Options {
			v.Options = append(v.Options, web.QuestionOptionView{Key: o.Key, Text: o.Text, Correct: correct[o.Key]})
		}
	case question.TypeTrueFalseMulti:
		for i, s := range q.Payload.Statements {
			val := ""
			if i < len(q.AnswerKey.Booleans) {
				val = strconv.FormatBool(q.AnswerKey.Booleans[i])
			}
			v.Statements = append(v.Statements, web.QuestionStatementView{Text: s.Text, Value: val})
		}
	case question.TypeAgreeDisagree:
		for _, s := range q.Payload.Statements {
			v.Statements = append(v.Statements, web.QuestionStatementView{Text: s.Text})
		}
	case question.TypeShortAnswer:
		v.Texts = append(v.Texts, q.AnswerKey.Texts...)
	case question.TypeMatching, question.TypeMatchingMany:
		for _, p := range q.Payload.Pairs {
			v.Pairs = append(v.Pairs, web.QuestionPairView{Left: p.Left, Right: p.Right})
		}
		v.Distractors = append(v.Distractors, q.Payload.Distractors...)
	case question.TypeOrdering:
		// Form menyimpan urutan yang tampil sebagai kunci.
		items := q.AnswerKey.Order
		if len(items) != len(q.Payload.Items) {
			items = q.Payload.Items
		}
		for _, it := range items {
			v.Items = append(v.Items, web.QuestionItemView{Text: it})
		}
	case question.TypeMatrixText, question.TypeMatrixCheck:
		v.Columns = append(v.Columns, q.Payload.Columns...)
		for i, r := range q.Payload.Rows {
			v.Rows = append(v.Rows, web.QuestionMatrixRowView{Label: r.Label, Cells: matrixKeyRow(q, i)})
		}
	case question.TypeCategorize:
		for _, cat := range q.Payload.Categories {
			v.Categories = append(v.Categories, web.QuestionCategoryView{Name: cat.Name, Items: cat.Items})
		}
	case question.TypeCloze:
		v.ClozeText = q.Payload.ClozeText
		for i, b := range q.Payload.Blanks {
			v.Blanks = append(v.Blanks, web.QuestionBlankView{Index: i + 1, Text: b.Text})
		}
	case question.TypeImageLabel:
		v.ImageID = q.Payload.ImageID
		for _, l := range q.Payload.Labels {
			v.Labels = append(v.Labels, web.QuestionLabelView{Key: l.Key, X: strconv.FormatFloat(l.X, 'f', -1, 64), Y: strconv.FormatFloat(l.Y, 'f', -1, 64)})
		}
	}
	return v
}

// matrixKeyRow mengambil kunci satu baris matriks dari AnswerKey. Sel di
// Payload tidak dipakai karena kosong pada soal hasil impor Word.
func matrixKeyRow(q *service.Question, row int) []string {
	n := len(q.Payload.Columns)
	cells := make([]string, n)
	for j := range cells {
		k := row*n + j
		switch {
		case q.Type == question.TypeMatrixCheck:
			if k < len(q.AnswerKey.Checks) && q.AnswerKey.Checks[k] {
				cells[j] = "1"
			}
		case k < len(q.AnswerKey.Cells):
			cells[j] = q.AnswerKey.Cells[k]
		}
	}
	return cells
}

// splitLines memecah teks per baris dan membuang baris kosong.
func splitLines(s string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// stripHTML membuang tag HTML sederhana dari teks soal. Tanda "<" yang bukan
// awal tag (mis. "x < y") tetap dipertahankan.
func stripHTML(s string) string {
	return strings.TrimSpace(htmlTagRe.ReplaceAllString(s, ""))
}

func optionKeyFor(i int) string {
	if i < 26 {
		return string(rune('A' + i)) //nolint:gosec // i < 26
	}
	return fmt.Sprintf("O%d", i+1)
}

func (a *App) questionNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "soal tidak ditemukan")
	}
	return err
}

func questionErrMsg(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, service.ErrNotFound) {
		return "Soal tidak ditemukan"
	}
	if errors.Is(err, service.ErrQuestionAnswered) || errors.Is(err, service.ErrBankLocked) || errors.Is(err, service.ErrBankNotOwner) {
		return bankErrMsg(err)
	}
	if msg, ok := strings.CutPrefix(err.Error(), service.ErrValidation.Error()+": "); ok {
		return msg
	}
	if errors.Is(err, service.ErrValidation) {
		return "Data soal tidak valid"
	}
	return "Gagal menyimpan soal"
}

var (
	htmlTagRe   = regexp.MustCompile(`<[/!a-zA-Z][^>]*>`)
	htmlMediaRe = regexp.MustCompile(`(?i)<(img|audio|video)\b`)
)

// plainLabel mengubah isian rich text menjadi teks polos untuk ringkasan.
// Isian yang hanya berisi media ditampilkan sebagai penanda.
func plainLabel(v string) string {
	t := strings.TrimSpace(html.UnescapeString(strings.ReplaceAll(stripHTML(v), "&nbsp;", " ")))
	if t == "" && htmlMediaRe.MatchString(v) {
		return "[media]"
	}
	return t
}

func plainLabels(vs []string) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, plainLabel(v))
	}
	return out
}

// normalizeRichHTML mengosongkan keluaran editor yang tidak berisi teks atau
// media (mis. "<br>" atau "<p></p>") agar validasi isian kosong tetap berlaku.
func normalizeRichHTML(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || htmlMediaRe.MatchString(v) {
		return v
	}
	plain := strings.ReplaceAll(htmlTagRe.ReplaceAllString(v, ""), "&nbsp;", "")
	if strings.TrimSpace(plain) == "" {
		return ""
	}
	return v
}
