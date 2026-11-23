package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) handleBankPrint(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	bank, err := a.banks.Get(c.UserContext(), bankID)
	if err != nil {
		return a.bankNotFound(err)
	}
	rows, _, err := a.questions.List(c.UserContext(), bankID, service.QuestionFilter{Page: 1, PerPage: 500})
	if err != nil {
		a.log.Error("bank print list", "err", err)
		return err
	}
	withKey := c.Query("kunci") == "1"
	p := web.PrintBank{
		BankID:      bankID.String(),
		Code:        bank.Code,
		Name:        bank.Name,
		SubjectName: bank.SubjectName,
		AuthorName:  bank.AuthorName,
		Description: bank.Description,
		WithKey:     withKey,
	}
	if a.settings != nil {
		ctx := c.UserContext()
		p.SchoolName, _ = a.settings.Get(ctx, "school.name")
		p.SchoolCity, _ = a.settings.Get(ctx, "school.city")
		p.SchoolAddr, _ = a.settings.Get(ctx, "school.address")
		p.SchoolLogo, _ = a.settings.Get(ctx, "school.logo")
		p.SchoolKop, _ = a.settings.Get(ctx, "school.header")
	}
	for i, q := range rows {
		pq := printQuestionFrom(q, i+1)
		p.Questions = append(p.Questions, pq)
		if withKey {
			p.KeyLines = append(p.KeyLines, answerSummary(q))
		}
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.PrintPage(p))
}

func printQuestionFrom(q service.Question, number int) web.PrintQuestion {
	p := q.Payload
	out := web.PrintQuestion{
		Number:     number,
		TypeName:   q.Type.String(),
		Text:       p.Text,
		MediaID:    p.MediaID,
		AudioID:    p.AudioID,
		ImageID:    p.ImageID,
		ClozeText:  p.ClozeText,
		Columns:    p.Columns,
		Rows:       p.Rows,
		Categories: p.Categories,
		BlankCount: len(p.Blanks),
		LabelCount: len(p.Labels),
		Items:      p.Items,
	}
	for _, o := range p.Options {
		out.Options = append(out.Options, web.PrintOption{Key: o.Key, Text: o.Text})
	}
	for _, pr := range p.Pairs {
		out.Pairs = append(out.Pairs, web.PrintPair{Left: pr.Left, Right: pr.Right})
	}
	for _, st := range p.Statements {
		out.Statements = append(out.Statements, web.PrintStatement{Text: st.Text})
	}
	return out
}
