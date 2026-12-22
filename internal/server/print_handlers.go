package server

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/domain/question"
	"nalar/internal/richtext"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) handleBankPrint(c *fiber.Ctx) error {
	bank, err := a.bankFor(c, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	bankID := bank.ID
	// Semua soal bank dicetak (dulu dipotong diam-diam di 500 soal).
	rows, err := a.allBankQuestions(c.UserContext(), bankID)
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
			p.KeyLines = append(p.KeyLines, printKeyLine(q, pq))
		}
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.PrintPage(p))
}

// printQuestionFrom menyusun soal cetak dari clientView, saringan yang juga
// dipakai halaman ujian, supaya naskah tanpa kunci tidak memuat jawaban.
// Seed-nya id soal: urutan acak sama di setiap cetakan, dengan atau tanpa kunci.
func printQuestionFrom(q service.Question, number int) web.PrintQuestion {
	p := q.Payload
	if q.Type == question.TypeOrdering && len(q.AnswerKey.Order) == len(p.Items) {
		p.Items = q.AnswerKey.Order
	}
	v := clientView(p, q.ID.String(), false, func(html string) string { return html })
	out := web.PrintQuestion{
		Number:     number,
		TypeName:   q.Type.String(),
		Text:       v.Text,
		MediaID:    v.MediaID,
		HasAudio:   v.AudioID != "",
		ImageID:    v.ImageID,
		Lefts:      v.Lefts,
		Statements: v.Statements,
		Agree:      q.Type == question.TypeAgreeDisagree,
		Items:      v.Items,
		Columns:    v.Columns,
		Rows:       v.Rows,
		Categories: v.Categories,
		LabelKeys:  v.LabelKeys,
	}
	out.ClozeText, out.LooseBlanks = printCloze(v.ClozeText, v.BlankCount)
	for _, o := range v.Options {
		out.Options = append(out.Options, web.PrintOption{Key: o.Key, Text: o.Text, MediaID: o.MediaID})
	}
	for i, r := range v.Rights {
		out.Rights = append(out.Rights, web.PrintOption{Key: optionLetter(i), Text: r})
	}
	for _, pt := range v.Points {
		out.Points = append(out.Points, web.PrintPoint{X: pt.X, Y: pt.Y})
	}
	return out
}

// printKeyLine adalah kunci satu soal di lembar kunci. Kunci menjodohkan
// memakai nomor dan huruf pilihan yang tercetak di naskah.
func printKeyLine(q service.Question, pq web.PrintQuestion) string {
	if len(pq.Lefts) == 0 {
		return answerSummary(q)
	}
	right := make(map[string]string, len(q.AnswerKey.Pairs))
	for _, p := range q.AnswerKey.Pairs {
		right[richtext.Field(p.Left)] = richtext.Field(p.Right)
	}
	// Sisi kiri ganda (soal lama) tidak bisa ditulis sebagai nomor = huruf.
	if len(right) != len(pq.Lefts) {
		return answerSummary(q)
	}
	parts := make([]string, 0, len(pq.Lefts))
	for i, l := range pq.Lefts {
		at := slices.IndexFunc(pq.Rights, func(o web.PrintOption) bool { return o.Text == right[l] })
		if at < 0 {
			return answerSummary(q)
		}
		parts = append(parts, strconv.Itoa(i+1)+" = "+pq.Rights[at].Key+" ("+plainLabel(right[l])+")")
	}
	return strings.Join(parts, "; ")
}

// optionLetter: 0 = A, 25 = Z, 26 = AA.
func optionLetter(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// clozeToken sama dengan penanda rumpang di exam.js: {{1}} atau [1].
var clozeToken = regexp.MustCompile(`\{\{\s*(\d+)\s*\}\}|\[(\d+)\]`)

// printCloze mengganti penanda rumpang dengan titik-titik bernomor dan
// mengembalikan nomor rumpang yang tidak punya penanda di teks.
func printCloze(text string, n int) (string, []int) {
	used := make([]bool, n)
	out := clozeToken.ReplaceAllStringFunc(text, func(tok string) string {
		k, err := strconv.Atoi(strings.Trim(tok, "{}[] \t"))
		if err != nil || k < 1 || k > n {
			return tok
		}
		used[k-1] = true
		return "(" + strconv.Itoa(k) + ") ...................."
	})
	var loose []int
	for i, u := range used {
		if !u {
			loose = append(loose, i+1)
		}
	}
	return out, loose
}
