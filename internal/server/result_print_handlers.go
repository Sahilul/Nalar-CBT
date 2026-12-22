package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/question"
	"nalar/internal/web"
)

// registerResultPrintRoutes mendaftarkan halaman cetak hasil dan ledger.
func (a *App) registerResultPrintRoutes(admin fiber.Router) {
	admin.Get("/hasil/cetak", a.requirePerm("hasil.detail"), a.handleResultPrint)
	admin.Get("/ledger/cetak", a.requirePerm("ledger.view"), a.handleLedgerPrint)
}

func (a *App) printSchool(c *fiber.Ctx) web.PrintSchool {
	var s web.PrintSchool
	if a.settings == nil {
		return s
	}
	ctx := c.UserContext()
	s.Name, _ = a.settings.Get(ctx, "school.name")
	s.City, _ = a.settings.Get(ctx, "school.city")
	s.Addr, _ = a.settings.Get(ctx, "school.address")
	s.Logo, _ = a.settings.Get(ctx, "school.logo")
	s.Kop, _ = a.settings.Get(ctx, "school.header")
	return s
}

func fmtScorePtr(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f", *v)
}

// handleResultPrint menampilkan lembar hasil satu peserta siap cetak.
func (a *App) handleResultPrint(c *fiber.Ctx) error {
	aid, err := uuid.Parse(c.Query("attempt_id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Attempt tidak valid")
	}
	if !a.canSeeAttempt(c, aid) {
		return fiber.NewError(fiber.StatusForbidden, "Jadwal ini bukan mapel yang Anda koreksi")
	}
	d, err := a.results.Detail(c.UserContext(), aid)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Hasil tidak ditemukan")
	}
	p := web.ResultPrint{
		School:    a.printSchool(c),
		ExamNo:    d.ExamNo,
		Name:      d.StudentName,
		Major:     d.MajorName,
		Schedule:  d.ScheduleName,
		Event:     d.EventName,
		Status:    attemptStatusLabel(d.Status),
		Score:     fmtScorePtr(d.Score),
		BlurCount: int(d.BlurCount),
		WithKey:   c.Query("kunci") == "1",
	}
	if att, aerr := a.exams.GetAttempt(c.UserContext(), aid); aerr == nil {
		p.Tries = int(att.TryNo)
	}
	if d.StartedAt != nil {
		p.StartedAt = d.StartedAt.Local().Format("02/01/2006 15:04")
	}
	if d.SubmittedAt != nil {
		p.SubmittedAt = d.SubmittedAt.Local().Format("02/01/2006 15:04")
	}
	for _, an := range d.Answers {
		var pl struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(an.Payload, &pl)
		text := strings.TrimSpace(stripHTML(pl.Text))
		if r := []rune(text); len(r) > 300 {
			text = string(r[:300]) + "..."
		}
		p.Answers = append(p.Answers, web.ResultPrintAnswer{
			Number:   int(an.Sequence),
			Part:     int(an.PartIndex) + 1,
			TypeName: question.Type(an.QuestionType).String(),
			Text:     text,
			Answer:   answerPlain(an.QuestionType, an.Answer),
			Key:      keyPlain(an.QuestionType, an.AnswerKey),
			Doubtful: an.IsDoubtful,
		})
	}
	return renderHTML(c, web.ResultPrintPage(p))
}

// handleLedgerPrint menampilkan ledger nilai satu event siap cetak.
func (a *App) handleLedgerPrint(c *fiber.Ctx) error {
	eid, err := uuid.Parse(c.Query("event_id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Event tidak valid")
	}
	ctx := c.UserContext()
	ev, err := a.events.GetEvent(ctx, eid)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Event tidak ditemukan")
	}
	ledger, err := a.ledgers.ByEvent(ctx, eid)
	if err != nil {
		return err
	}
	set, err := a.studentSetFromQuery(c)
	if err != nil {
		return err
	}
	ledger.Keep(set)
	p := web.LedgerPrint{School: a.printSchool(c), Event: ev.Name}
	for _, col := range ledger.Columns {
		p.Columns = append(p.Columns, col.ScheduleName)
	}
	for _, r := range ledger.Rows {
		row := web.LedgerPrintRow{ExamNo: r.ExamNo, Name: r.StudentName, Major: r.MajorName,
			Total: fmt.Sprintf("%.2f", r.Total), Average: fmtScorePtr(r.Average), Rank: "-"}
		if r.Rank > 0 {
			row.Rank = strconv.Itoa(r.Rank)
		}
		for _, cell := range r.Cells {
			v := fmtScorePtr(cell.Score)
			if cell.State == "pending" {
				v = "menunggu"
			}
			row.Cells = append(row.Cells, v)
		}
		p.Rows = append(p.Rows, row)
	}
	for _, v := range ledger.ClassAverage {
		p.ClassAverage = append(p.ClassAverage, fmtScorePtr(v))
	}
	return renderHTML(c, web.LedgerPrintPage(p))
}

func joinAny(v []any, sep string) string {
	out := make([]string, 0, len(v))
	for _, x := range v {
		switch t := x.(type) {
		case nil:
			out = append(out, "-")
		case string:
			t = plainLabel(t)
			if t == "" {
				t = "-"
			}
			out = append(out, t)
		case bool:
			if t {
				out = append(out, "B")
			} else {
				out = append(out, "S")
			}
		case []any:
			out = append(out, joinAny(t, "/"))
		default:
			out = append(out, fmt.Sprint(t))
		}
	}
	return strings.Join(out, sep)
}

// answerPlain memformat jawaban peserta menjadi teks (padanan answerText di pages.js).
func answerPlain(typ int16, raw json.RawMessage) string {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return "-"
	}
	str := func(k string) string {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
		return "-"
	}
	list := func(k string, sep string) string {
		if v, ok := m[k].([]any); ok && len(v) > 0 {
			return joinAny(v, sep)
		}
		return "-"
	}
	switch typ {
	case 1, 3, 15:
		return str("choice")
	case 4:
		return list("choices", ", ")
	case 2, 6, 9:
		t := str("text")
		if v, ok := m["images"].([]any); ok && len(v) > 0 {
			t += fmt.Sprintf(" [Lampiran gambar: %d]", len(v))
		}
		return t
	case 5, 10:
		v, _ := m["pairs"].([]any)
		parts := make([]string, 0, len(v))
		for _, x := range v {
			if p, ok := x.(map[string]any); ok {
				parts = append(parts, plainLabel(fmt.Sprint(p["left"]))+" - "+plainLabel(fmt.Sprint(p["right"])))
			}
		}
		if len(parts) == 0 {
			return "-"
		}
		return strings.Join(parts, "; ")
	case 7:
		return list("order", ", ")
	case 8:
		return list("booleans", ", ")
	case 11:
		return list("cells", ", ")
	case 12:
		return list("checks", "; ")
	case 13:
		return list("groups", " | ")
	case 14:
		return list("blanks", ", ")
	case 16:
		return list("labels", ", ")
	}
	return string(raw)
}

// keyPlain memformat kunci jawaban menjadi teks.
func keyPlain(typ int16, raw json.RawMessage) string {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return "-"
	}
	switch typ {
	case 2, 9:
		if s, ok := m["reference"].(string); ok && s != "" {
			return s
		}
		return "-"
	case 6:
		if v, ok := m["texts"].([]any); ok && len(v) > 0 {
			return joinAny(v, " / ")
		}
		return "-"
	}
	return answerPlain(typ, raw)
}

func attemptStatusLabel(s string) string {
	switch s {
	case "not_started":
		return "Belum mulai"
	case "in_progress":
		return "Mengerjakan"
	case "paused":
		return "Jeda"
	case "transition":
		return "Pindah bagian"
	case "submitted":
		return "Selesai"
	case "graded":
		return "Dinilai"
	}
	return s
}
