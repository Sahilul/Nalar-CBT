package server

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/excel"
	"nalar/internal/service"
)

// registerExportRoutes mendaftarkan rute export hasil dan ledger.
func (a *App) registerExportRoutes(admin fiber.Router) {
	admin.Get("/hasil/export", a.requirePerm("hasil.view"), a.handleResultExport)
	admin.Get("/ledger/export", a.requirePerm("ledger.view"), a.handleLedgerExport)
	admin.Get("/summary/export", a.requirePerm("summary.view"), a.handleSummaryExport)
}

// handleResultExport mengunduh hasil ujian satu jadwal sebagai Excel. Isinya
// sama dengan tabel di layar: semua peserta terdaftar (termasuk yang belum
// ikut) dengan saringan yang sama (resultRoster).
func (a *App) handleResultExport(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	if !a.canCorrect(c, sid) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	v, err := a.resultRoster(c, sid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil")
	}
	headers := []string{"No Ujian", "Nama", "Jurusan", "Ruang", "Status", "Nilai", "Mulai", "Selesai", "Keluar Layar"}
	data := make([][]any, 0, len(v.kept))
	for _, r := range v.kept {
		var score any
		if r.Score != nil {
			score = *r.Score
		}
		var started, submitted any
		if r.StartedAt != nil {
			started = r.StartedAt.Local().Format("2006-01-02 15:04")
		}
		if r.SubmittedAt != nil {
			submitted = r.SubmittedAt.Local().Format("2006-01-02 15:04")
		}
		data = append(data, []any{r.ExamNo, r.StudentName, r.MajorName, r.RoomName, rosterStateLabel(r), score, started, submitted, r.BlurCount})
	}
	buf, err := excel.ExportTable("Hasil", headers, data)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat file")
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="hasil-%s.xlsx"`, sid))
	return c.Send(buf)
}

// rosterStateLabel: label status seperti lencana di tabel Hasil ujian.
func rosterStateLabel(r service.RosterRow) string {
	switch r.State {
	case "pending":
		return "Menunggu koreksi"
	case "absent":
		return "Belum ikut"
	}
	return attemptStatusLabel(r.Status)
}

// handleLedgerExport mengunduh ledger peserta per event sebagai Excel.
func (a *App) handleLedgerExport(c *fiber.Ctx) error {
	eid, err := uuid.Parse(c.Query("event_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Event tidak valid")
	}
	ledger, err := a.ledgers.ByEvent(c.UserContext(), eid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat ledger")
	}
	set, err := a.studentSetFromQuery(c)
	if err != nil {
		return err
	}
	ledger.Keep(set)
	headers := []string{"No Ujian", "Nama", "Jurusan"}
	for _, col := range ledger.Columns {
		headers = append(headers, col.ScheduleName)
	}
	headers = append(headers, "Total", "Rata-rata", "Peringkat")
	data := make([][]any, 0, len(ledger.Rows)+1)
	for _, r := range ledger.Rows {
		row := []any{r.ExamNo, r.StudentName, r.MajorName}
		for _, cell := range r.Cells {
			row = append(row, ledgerExcelCell(cell))
		}
		row = append(row, r.Total, floatOrNil(r.Average), rankOrNil(r.Rank))
		data = append(data, row)
	}
	avgRow := []any{"", "Rata-rata kelas", ""}
	for _, v := range ledger.ClassAverage {
		avgRow = append(avgRow, floatOrNil(v))
	}
	avgRow = append(avgRow, nil, nil, nil)
	data = append(data, avgRow)
	buf, err := excel.ExportTable("Ledger", headers, data)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat file")
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="ledger-%s.xlsx"`, eid))
	return c.Send(buf)
}

// handleSummaryExport mengunduh statistik butir satu bank sebagai Excel.
func (a *App) handleSummaryExport(c *fiber.Ctx) error {
	bid, err := uuid.Parse(c.Query("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	// Guru hanya untuk bank yang boleh ia baca (sama dengan halaman Analisis soal).
	if _, err := a.bankByID(c, bid, service.BankRead); err != nil {
		return bankPageErr(err)
	}
	items, err := a.statistics.Items(c.UserContext(), bid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat statistik")
	}
	headers := []string{"No", "Tipe", "Sampel", "Benar", "P", "Daya Beda", "Distraktor"}
	data := make([][]any, 0, len(items))
	for _, it := range items {
		dist := ""
		for k, v := range it.Distractors {
			if dist != "" {
				dist += "; "
			}
			dist += fmt.Sprintf("%s=%d", k, v)
		}
		data = append(data, []any{it.Sequence, it.QuestionType, it.SampleSize, it.CorrectCount, it.PValue, it.Discrimination, dist})
	}
	buf, err := excel.ExportTable("Summary", headers, data)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat file")
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="summary-%s.xlsx"`, bid))
	return c.Send(buf)
}

// ledgerExcelCell: nilai, "Menunggu" bila belum dinilai, kosong bila belum ikut.
func ledgerExcelCell(c service.LedgerCell) any {
	switch c.State {
	case "scored":
		return *c.Score
	case "pending":
		return "Menunggu"
	case "running":
		return "Mengerjakan"
	}
	return nil
}

func floatOrNil(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func rankOrNil(r int) any {
	if r == 0 {
		return nil
	}
	return r
}
