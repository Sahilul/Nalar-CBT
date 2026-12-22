package server

import (
	"nalar/internal/paths"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/question"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) handleQuestionPreview(c *fiber.Ctx) error {
	qid, err := uuid.Parse(c.Params("qid"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "soal tidak ditemukan")
	}
	bank, err := a.bankFor(c, service.BankPreview)
	if err != nil {
		return bankPageErr(err)
	}
	bankID := bank.ID
	q, err := a.questions.Get(c.UserContext(), qid)
	if err != nil {
		return a.questionNotFound(err)
	}
	if q.BankID != bankID {
		return fiber.NewError(fiber.StatusNotFound, "soal tidak ditemukan")
	}
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return fiber.ErrUnauthorized
	}
	number := 1
	if n, err := strconv.Atoi(c.Query("n")); err == nil && n > 0 {
		number = n
	}
	view := questionPreviewView(*q, number)
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.QuestionPreviewPage(sess, groups, can, bankID.String(), bank.Name, view, csrf))
}

func questionPreviewView(q service.Question, number int) web.QuestionPreviewView {
	p := q.Payload
	v := web.QuestionPreviewView{
		ID:        q.ID.String(),
		Number:    number,
		TypeName:  q.Type.String(),
		TypeCode:  q.Type.Info().Code,
		Text:      p.Text,
		MediaID:   p.MediaID,
		AudioID:   p.AudioID,
		MaxPlay:   p.MaxPlay,
		ImageID:   p.ImageID,
		ClozeText: p.ClozeText,
		Manual:    q.Type.IsManual(),
	}
	for _, o := range p.Options {
		v.Options = append(v.Options, web.QuestionPreviewOption{
			Key:     o.Key,
			Text:    o.Text,
			MediaID: o.MediaID,
			Correct: o.Correct || o.Key == q.AnswerKey.Choice || slices.Contains(q.AnswerKey.Choices, o.Key),
		})
	}
	for _, pr := range p.Pairs {
		v.Pairs = append(v.Pairs, web.QuestionPreviewPair{Left: pr.Left, Right: pr.Right})
	}
	v.Distractors = p.Distractors
	v.Items = p.Items
	for i, st := range p.Statements {
		key := st.Key
		if key == "" && q.Type == question.TypeTrueFalseMulti && i < len(q.AnswerKey.Booleans) {
			key = "Salah"
			if q.AnswerKey.Booleans[i] {
				key = "Benar"
			}
		}
		v.Statements = append(v.Statements, web.QuestionPreviewStatement{Text: st.Text, Key: key})
	}
	v.Columns = p.Columns
	v.Rows = p.Rows
	v.Categories = p.Categories
	v.Blanks = p.Blanks
	v.Labels = p.Labels
	v.AnswerSummary = answerSummary(q)
	return v
}

func answerSummary(q service.Question) string {
	k := q.AnswerKey
	switch q.Type {
	case question.TypeSingleChoice, question.TypeListening, question.TypeMultipleChoice:
		if k.Choice != "" {
			return k.Choice
		}
		if len(k.Choices) > 0 {
			return strings.Join(k.Choices, ", ")
		}
	case question.TypeEssay, question.TypeAgreeDisagree:
		return k.Reference
	case question.TypeMatching, question.TypeMatchingMany:
		parts := make([]string, 0, len(k.Pairs))
		for _, p := range k.Pairs {
			parts = append(parts, plainLabel(p.Left)+" -> "+plainLabel(p.Right))
		}
		return strings.Join(parts, "; ")
	case question.TypeOrdering:
		return strings.Join(plainLabels(k.Order), " -> ")
	case question.TypeTrueFalseMulti:
		parts := make([]string, 0, len(k.Booleans))
		for _, b := range k.Booleans {
			if b {
				parts = append(parts, "Benar")
			} else {
				parts = append(parts, "Salah")
			}
		}
		return strings.Join(parts, ", ")
	case question.TypeMatrixText, question.TypeMatrixCheck:
		return matrixSummary(q)
	case question.TypeCategorize:
		var parts []string
		for _, c := range q.Payload.Categories {
			for _, it := range c.Items {
				if i := len(parts); i < len(k.Groups) {
					parts = append(parts, plainLabel(it)+": "+plainLabel(k.Groups[i]))
				}
			}
		}
		return strings.Join(parts, "; ")
	case question.TypeCloze:
		return strings.Join(k.Blanks, ", ")
	case question.TypeImageLabel:
		return strings.Join(k.Labels, ", ")
	}
	if len(k.Texts) > 0 {
		return strings.Join(k.Texts, " / ")
	}
	return ""
}

// matrixSummary menulis kunci matriks per baris: isi tiap sel, atau nama kolom
// yang dicentang.
func matrixSummary(q service.Question) string {
	k, cols := q.AnswerKey, q.Payload.Columns
	parts := make([]string, 0, len(q.Payload.Rows))
	for ri, r := range q.Payload.Rows {
		var vals []string
		for ci, col := range cols {
			at := ri*len(cols) + ci
			if at < len(k.Cells) {
				vals = append(vals, plainLabel(col)+" = "+k.Cells[at])
			}
			if at < len(k.Checks) && k.Checks[at] {
				vals = append(vals, plainLabel(col))
			}
		}
		if len(vals) == 0 {
			vals = append(vals, "-")
		}
		parts = append(parts, plainLabel(r.Label)+": "+strings.Join(vals, ", "))
	}
	return strings.Join(parts, "; ")
}

func (a *App) handleBankTransfer(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankWrite)
	if err != nil {
		if b == nil {
			return bankPageErr(err)
		}
		return c.Redirect(paths.Admin+"/banksoal/"+b.ID.String()+"/edit?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	id := b.ID
	raw := strings.TrimSpace(c.FormValue("author_id"))
	authorID, err := uuid.Parse(raw)
	if err != nil {
		return c.Redirect(paths.Admin+"/banksoal/"+id.String()+"/edit?err="+url.QueryEscape("Pemilik tidak valid"), fiber.StatusSeeOther)
	}
	if err := a.banks.TransferOwner(c.UserContext(), id, authorID); err != nil {
		return c.Redirect(paths.Admin+"/banksoal/"+id.String()+"/edit?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "bank.transfer", id.String(), map[string]any{"author": authorID.String()})
	return c.Redirect(paths.Admin+"/banksoal/"+id.String()+"/edit?ok="+url.QueryEscape("Pemilik bank soal dipindahkan"), fiber.StatusSeeOther)
}
