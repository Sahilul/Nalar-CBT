package server

import (
	"context"
	"nalar/internal/paths"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/question"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

// questionSlot adalah satu nomor soal pada mode isi berbasis komposisi.
type questionSlot struct {
	Type     question.Type
	Question *service.Question
	Extra    bool
}

// buildQuestionSlots menyusun nomor soal dari komposisi bank. Soal yang sudah
// ada diletakkan pada nomor sesuai urutannya bila nomor itu bertipe sama dan
// masih kosong; sisanya mengisi nomor kosong bertipe sama secara berurutan.
// Soal yang tidak muat di komposisi menjadi nomor tambahan.
func buildQuestionSlots(limits []service.BankLimit, qs []service.Question) []questionSlot {
	var slots []questionSlot
	for _, l := range limits {
		t := question.Type(l.QuestionType)
		if !t.Valid() {
			continue
		}
		// Batas jaga-jaga untuk data lama (lihat service.MaxQuestionsPerType).
		n := l.MaxQuestions
		if n > service.MaxQuestionsPerType {
			n = service.MaxQuestionsPerType
		}
		for i := int32(0); i < n; i++ {
			slots = append(slots, questionSlot{Type: t})
		}
	}
	placed := make([]bool, len(qs))
	for i := range qs {
		n := int(qs[i].Sequence)
		if n >= 1 && n <= len(slots) && slots[n-1].Question == nil && slots[n-1].Type == qs[i].Type {
			slots[n-1].Question = &qs[i]
			placed[i] = true
		}
	}
	for i := range qs {
		if placed[i] {
			continue
		}
		for k := range slots {
			if slots[k].Question == nil && slots[k].Type == qs[i].Type {
				slots[k].Question = &qs[i]
				placed[i] = true
				break
			}
		}
	}
	for i := range qs {
		if !placed[i] {
			slots = append(slots, questionSlot{Type: qs[i].Type, Question: &qs[i], Extra: true})
		}
	}
	return slots
}

// allBankQuestions memuat seluruh soal bank (urut sequence) per halaman.
func (a *App) allBankQuestions(ctx context.Context, bankID uuid.UUID) ([]service.Question, error) {
	const per = 200
	var out []service.Question
	for page := 1; ; page++ {
		rows, total, err := a.questions.List(ctx, bankID, service.QuestionFilter{Page: page, PerPage: per})
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < per || int64(len(out)) >= total {
			return out, nil
		}
	}
}

func (a *App) loadQuestionSlots(ctx context.Context, bankID uuid.UUID) (*service.QuestionBank, []questionSlot, error) {
	bank, err := a.banks.Get(ctx, bankID)
	if err != nil {
		return nil, nil, a.bankNotFound(err)
	}
	qs, err := a.allBankQuestions(ctx, bankID)
	if err != nil {
		return nil, nil, err
	}
	return bank, buildQuestionSlots(bank.Limits, qs), nil
}

// defaultOptionRows: jumlah opsi awal soal baru. PG dan Listening memakai
// bawaan PG, PGX memakai bawaan PGX; tipe lain tidak punya opsi.
func defaultOptionRows(limits []service.BankLimit, t question.Type) int {
	switch t {
	case question.TypeSingleChoice, question.TypeListening:
		return service.LimitOptionCount(limits, int16(question.TypeSingleChoice))
	case question.TypeMultipleChoice:
		return service.LimitOptionCount(limits, int16(question.TypeMultipleChoice))
	}
	return 0
}

func fillURL(bankID uuid.UUID, n int, key, msg string) string {
	u := paths.Admin + "/banksoal/" + bankID.String() + "/soal?n=" + strconv.Itoa(n)
	if msg != "" {
		u += "&" + key + "=" + url.QueryEscape(msg)
	}
	return u
}

func (a *App) handleQuestionFill(c *fiber.Ctx) error {
	if _, err := a.bankFor(c, service.BankRead); err != nil {
		return bankPageErr(err)
	}
	bankID := uuid.MustParse(c.Params("id"))
	bank, slots, err := a.loadQuestionSlots(c.UserContext(), bankID)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(c.Query("n"))
	if n < 1 || n > len(slots) {
		n = 1
		for i, s := range slots {
			if s.Question == nil {
				n = i + 1
				break
			}
		}
	}
	var form *web.QuestionFormView
	if len(slots) > 0 {
		s := slots[n-1]
		if s.Question != nil {
			form = questionViewFromService(s.Question, bank.Name)
			if has, err := a.questions.HasAnswers(c.UserContext(), s.Question.ID); err == nil {
				form.HasAnswers = has
			}
		} else {
			form = &web.QuestionFormView{BankID: bankID.String(), BankName: bank.Name, Type: int16(s.Type), TypeName: s.Type.String()}
			// Soal baru PG/PGX/Listening dimulai dengan jumlah opsi bawaan bank.
			for i := 0; i < defaultOptionRows(bank.Limits, s.Type); i++ {
				form.Options = append(form.Options, web.QuestionOptionView{Key: optionKeyFor(i)})
			}
		}
	}
	return a.renderQuestionFill(c, bank, slots, n, form, c.Query("ok"), c.Query("err"))
}

func (a *App) renderQuestionFill(c *fiber.Ctx, bank *service.QuestionBank, slots []questionSlot, n int, form *web.QuestionFormView, flash, errMsg string) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return fiber.ErrUnauthorized
	}
	v := web.QuestionFillView{
		BankID:   bank.ID.String(),
		BankName: bank.Name,
		Current:  n,
		Form:     form,
		Flash:    flash,
		Err:      errMsg,
		Locked:   bank.IsLocked,
	}
	for i, s := range slots {
		sv := web.QuestionSlotView{Number: i + 1, Type: int16(s.Type), TypeName: s.Type.String(), Extra: s.Extra}
		if s.Question != nil {
			sv.QuestionID = s.Question.ID.String()
			sv.Incomplete = question.Question{Type: s.Question.Type, Payload: s.Question.Payload}.Incomplete()
			v.Filled++
			if i+1 == n && form != nil {
				form.Incomplete = sv.Incomplete
			}
		}
		v.Slots = append(v.Slots, sv)
	}
	if form != nil {
		form.BankID = bank.ID.String()
		form.BankName = bank.Name
		form.Sequence = int32(n) //nolint:gosec // jumlah nomor kecil
		fillQuestionFormDefaults(form)
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.QuestionFillPage(sess, groups, can, v, csrf))
}

func (a *App) handleQuestionFillSave(c *fiber.Ctx) error {
	n, _ := strconv.Atoi(c.FormValue("n"))
	if b, err := a.bankFor(c, service.BankWrite); err != nil {
		if b == nil {
			return bankPageErr(err)
		}
		return c.Redirect(fillURL(b.ID, max(n, 1), "err", bankErrMsg(err)), fiber.StatusSeeOther)
	}
	bankID := uuid.MustParse(c.Params("id"))
	bank, slots, err := a.loadQuestionSlots(c.UserContext(), bankID)
	if err != nil {
		return err
	}
	if n < 1 || n > len(slots) {
		return c.Redirect(fillURL(bankID, 1, "err", "Nomor soal tidak valid"), fiber.StatusSeeOther)
	}
	slot := slots[n-1]
	in, view := questionInputFrom(c)
	if in.Type != slot.Type {
		return c.Redirect(fillURL(bankID, n, "err", "Tipe soal tidak sesuai komposisi"), fiber.StatusSeeOther)
	}
	in.Sequence = int32(n) //nolint:gosec // jumlah nomor kecil
	var msg string
	if slot.Question == nil {
		if !authmw.Can(c, "soal.create") {
			return fiber.ErrForbidden
		}
		id, err := a.questions.Create(c.UserContext(), bankID, in)
		if err != nil {
			return a.renderQuestionFill(c, bank, slots, n, view, "", questionErrMsg(err))
		}
		a.audit(c, "question.create", id.String(), map[string]any{"bank": bankID.String(), "type": int16(in.Type)})
		msg = "Soal nomor " + strconv.Itoa(n) + " disimpan"
	} else {
		if !authmw.Can(c, "soal.update") {
			return fiber.ErrForbidden
		}
		view.ID = slot.Question.ID.String()
		if err := a.questions.Update(c.UserContext(), slot.Question.ID, in); err != nil {
			return a.renderQuestionFill(c, bank, slots, n, view, "", questionErrMsg(err))
		}
		a.audit(c, "question.update", slot.Question.ID.String(), map[string]any{"bank": bankID.String()})
		msg = "Soal nomor " + strconv.Itoa(n) + " diperbarui"
	}
	a.invalidatePaket(c, bankID)
	next := n
	if c.FormValue("next") == "1" && n < len(slots) {
		next = n + 1
	}
	return c.Redirect(fillURL(bankID, next, "ok", msg), fiber.StatusSeeOther)
}

// handleQuestionEditRedirect mengarahkan tautan lama /:qid/edit ke nomor soalnya.
func (a *App) handleQuestionEditRedirect(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	bankID := b.ID
	_, slots, err := a.loadQuestionSlots(c.UserContext(), bankID)
	if err != nil {
		return err
	}
	qid := c.Params("qid")
	for i, s := range slots {
		if s.Question != nil && s.Question.ID.String() == qid {
			return c.Redirect(fillURL(bankID, i+1, "", ""), fiber.StatusSeeOther)
		}
	}
	return fiber.NewError(fiber.StatusNotFound, "soal tidak ditemukan")
}
