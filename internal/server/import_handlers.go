package server

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/question"
	authmw "nalar/internal/http/authmw"
	"nalar/internal/importer"
	"nalar/internal/service"
	"nalar/internal/web"
)

// maxSoalImportBytes adalah batas ukuran berkas import soal.
const maxSoalImportBytes = 10 << 20

func (a *App) registerImportRoutes(admin fiber.Router) {
	g := admin.Group("/banksoal/:id/import", authmw.RequirePerm("bank.import"))
	g.Get("/", a.handleImportPage)
	g.Post("/", a.handleImportSubmit)
	g.Get("/template", a.handleImportTemplate)
}

// handleImportPage menampilkan halaman import kosong.
func (a *App) handleImportPage(c *fiber.Ctx) error {
	return a.renderImport(c, web.ImportPageView{})
}

// handleImportSubmit memproses pratinjau atau penyimpanan.
func (a *App) handleImportSubmit(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID bank soal tidak valid")
	}
	bank, err := a.banks.Get(c.UserContext(), bankID)
	if err != nil {
		return a.bankNotFound(err)
	}
	mode := c.FormValue("mode")
	raw := c.FormValue("raw")
	skipInvalid := c.FormValue("skip_invalid") == "1"

	var res importer.Result
	file, ferr := c.FormFile("file")
	switch {
	case ferr == nil && file != nil && file.Size > 0:
		if file.Size > maxSoalImportBytes {
			return a.renderImport(c, web.ImportPageView{
				BankID:   bankID.String(),
				BankName: bank.Name,
				ErrorMsg: "Ukuran berkas melebihi 10 MB",
			})
		}
		f, err := file.Open()
		if err != nil {
			return a.renderImport(c, web.ImportPageView{
				BankID:   bankID.String(),
				BankName: bank.Name,
				ErrorMsg: "Berkas tidak dapat dibaca",
			})
		}
		defer func() { _ = f.Close() }()
		data := make([]byte, file.Size)
		if _, err := f.Read(data); err != nil {
			return a.renderImport(c, web.ImportPageView{
				BankID:   bankID.String(),
				BankName: bank.Name,
				ErrorMsg: "Berkas tidak dapat dibaca",
			})
		}
		res = parseImportFile(file.Filename, data)
	case strings.TrimSpace(raw) != "":
		res = importer.Parse(raw)
	default:
		return a.renderImport(c, web.ImportPageView{
			BankID:   bankID.String(),
			BankName: bank.Name,
			ErrorMsg: "Pilih berkas atau tempel teks soal",
		})
	}

	if mode == "commit" {
		return a.commitImport(c, bankID, bank.Name, res, skipInvalid)
	}
	return a.renderImport(c, importPreviewView(bankID.String(), bank.Name, raw, res, skipInvalid))
}

// parseImportFile memilih parser sesuai ekstensi berkas.
func parseImportFile(name string, data []byte) importer.Result {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".xlsx"):
		return importer.ParseExcel(data)
	case strings.HasSuffix(lower, ".docx"):
		return importer.ParseDocx(data)
	default:
		return importer.Parse(string(data))
	}
}

// commitImport menyimpan soal hasil parsing ke bank soal.
func (a *App) commitImport(c *fiber.Ctx, bankID uuid.UUID, bankName string, res importer.Result, skipInvalid bool) error {
	if len(res.Questions) == 0 {
		return a.renderImport(c, importPreviewView(bankID.String(), bankName, "", res, skipInvalid))
	}
	saved := 0
	var saveErrs []importer.Error
	for i, q := range res.Questions {
		in := service.QuestionInput{
			Type:          q.Type,
			Payload:       q.Payload,
			AnswerKey:     q.AnswerKey,
			AbsoluteEval:  q.AbsoluteEval,
			CaseSensitive: q.CaseSensitive,
			Sequence:      int32(i + 1), //nolint:gosec // jumlah soal terbatas
		}
		if _, err := a.questions.Create(c.UserContext(), bankID, in); err != nil {
			saveErrs = append(saveErrs, importer.Error{Line: i + 1, Message: importSaveMessage(err)})
			if !skipInvalid {
				break
			}
			continue
		}
		saved++
	}
	a.audit(c, "bank.import", bankID.String(), map[string]any{
		"saved": saved,
		"total": len(res.Questions),
	})
	if len(saveErrs) > 0 {
		v := importPreviewView(bankID.String(), bankName, "", res, skipInvalid)
		v.Errors = append(v.Errors, toImportErrorRows(saveErrs)...)
		v.Message = fmt.Sprintf("%d soal tersimpan, %d gagal", saved, len(saveErrs))
		return a.renderImport(c, v)
	}
	return c.Redirect(
		fmt.Sprintf("/adm/banksoal/%s/soal?ok=%s", bankID, "Import selesai: "+fmt.Sprint(saved)+" soal"),
		fiber.StatusSeeOther,
	)
}

// importSaveMessage menerjemahkan error simpan menjadi pesan pengguna.
func importSaveMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrValidation):
		return "soal tidak valid"
	case errors.Is(err, service.ErrNotFound):
		return "bank soal tidak ditemukan"
	default:
		return "gagal menyimpan soal"
	}
}

// handleImportTemplate mengunduh template Excel import soal.
func (a *App) handleImportTemplate(c *fiber.Ctx) error {
	data, err := importer.ExcelTemplate()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "gagal membuat template")
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="template-import-soal.xlsx"`)
	return c.Send(data)
}

// renderImport menampilkan halaman import.
func (a *App) renderImport(c *fiber.Ctx, v web.ImportPageView) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return nil
	}
	if v.BankID == "" {
		v.BankID = c.Params("id")
	}
	if v.BankName == "" && v.BankID != "" {
		if id, err := uuid.Parse(v.BankID); err == nil {
			if bank, err := a.banks.Get(c.UserContext(), id); err == nil {
				v.BankName = bank.Name
			}
		}
	}
	return renderHTML(c, web.ImportPage(sess, groups, can, v, csrf))
}

// importPreviewView menyusun data pratinjau.
func importPreviewView(bankID, bankName, raw string, res importer.Result, skipInvalid bool) web.ImportPageView {
	v := web.ImportPageView{
		BankID:      bankID,
		BankName:    bankName,
		Raw:         raw,
		Total:       len(res.Questions) + len(res.Errors),
		Valid:       len(res.Questions),
		Invalid:     len(res.Errors),
		SkipInvalid: skipInvalid,
	}
	for i, q := range res.Questions {
		v.Preview = append(v.Preview, web.ImportPreviewRow{
			Number:   i + 1,
			TypeName: questionTypeNames[int16(q.Type)],
			Text:     truncateText(q.Payload.Text, 120),
			Answer:   importAnswerSummary(q),
		})
	}
	v.Errors = toImportErrorRows(res.Errors)
	return v
}

// toImportErrorRows mengubah error importer menjadi baris tampilan.
func toImportErrorRows(errs []importer.Error) []web.ImportErrorRow {
	out := make([]web.ImportErrorRow, 0, len(errs))
	for _, e := range errs {
		out = append(out, web.ImportErrorRow{Line: e.Line, Message: e.Message})
	}
	return out
}

// importAnswerSummary merangkum kunci jawaban untuk pratinjau.
func importAnswerSummary(q question.Question) string {
	switch {
	case q.AnswerKey.Choice != "":
		return q.AnswerKey.Choice
	case len(q.AnswerKey.Choices) > 0:
		return strings.Join(q.AnswerKey.Choices, ",")
	case len(q.AnswerKey.Texts) > 0:
		return strings.Join(q.AnswerKey.Texts, " / ")
	case len(q.AnswerKey.Order) > 0:
		return strings.Join(plainLabels(q.AnswerKey.Order), " > ")
	case len(q.AnswerKey.Blanks) > 0:
		return strings.Join(q.AnswerKey.Blanks, " / ")
	case len(q.AnswerKey.Labels) > 0:
		return strings.Join(q.AnswerKey.Labels, ", ")
	case len(q.AnswerKey.Groups) > 0:
		return strings.Join(plainLabels(q.AnswerKey.Groups), ", ")
	case len(q.AnswerKey.Pairs) > 0:
		parts := make([]string, 0, len(q.AnswerKey.Pairs))
		for _, p := range q.AnswerKey.Pairs {
			parts = append(parts, plainLabel(p.Left)+"="+plainLabel(p.Right))
		}
		return strings.Join(parts, "; ")
	case len(q.AnswerKey.Booleans) > 0:
		parts := make([]string, 0, len(q.AnswerKey.Booleans))
		for _, b := range q.AnswerKey.Booleans {
			if b {
				parts = append(parts, "B")
			} else {
				parts = append(parts, "S")
			}
		}
		return strings.Join(parts, ",")
	case len(q.AnswerKey.Cells) > 0:
		return strings.Join(q.AnswerKey.Cells, "|")
	case len(q.AnswerKey.Checks) > 0:
		parts := make([]string, 0, len(q.AnswerKey.Checks))
		for _, c := range q.AnswerKey.Checks {
			if c {
				parts = append(parts, "1")
			} else {
				parts = append(parts, "0")
			}
		}
		return strings.Join(parts, "|")
	case q.AnswerKey.Reference != "":
		return truncateText(q.AnswerKey.Reference, 60)
	}
	return "-"
}

// truncateText memotong teks panjang untuk pratinjau.
func truncateText(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
