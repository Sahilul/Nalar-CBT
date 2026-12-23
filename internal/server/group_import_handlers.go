package server

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// maxPasteNos membatasi jumlah nomor ujian dalam satu tempelan.
const maxPasteNos = 5000

// splitExamNos memecah teks tempelan (satu kolom Excel, baris, koma, titik
// koma, atau spasi) menjadi nomor ujian unik sesuai urutan, beserta jumlah
// nomor yang muncul lebih dari sekali.
func splitExamNos(raw string) (nos []string, dup int) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	})
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		f = service.NormalizeExamNo(strings.Trim(f, `"'`))
		if f == "" {
			continue
		}
		if seen[f] {
			dup++
			continue
		}
		seen[f] = true
		nos = append(nos, f)
	}
	return nos, dup
}

// groupNameByID mengembalikan nama group; string kosong bila tidak ada.
func (a *App) groupNameByID(c *fiber.Ctx, id uuid.UUID) (string, error) {
	rows, err := a.master.Groups(c.UserContext())
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if r.ID == id {
			return r.Name, nil
		}
	}
	return "", nil
}

// maxGroupCandidates membatasi hasil pencarian di modal Tambah anggota.
const maxGroupCandidates = 100

// handleGroupCandidates mengembalikan peserta yang belum menjadi anggota group
// untuk modal Tambah (JSON), disaring nama/nomor ujian dan jurusan.
func (a *App) handleGroupCandidates(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	members, err := a.master.GroupMembers(c.UserContext(), id)
	if err != nil {
		return err
	}
	inGroup := make(map[uuid.UUID]bool, len(members))
	for _, m := range members {
		inGroup[m.ID] = true
	}
	f := service.StudentFilter{Q: strings.TrimSpace(c.Query("q")), MajorID: c.Query("major")}
	rows, total, err := a.students.List(c.UserContext(), f, 1, maxGroupCandidates+len(members))
	if err != nil {
		return err
	}
	type cand struct {
		ID     string `json:"id"`
		ExamNo string `json:"exam_no"`
		Name   string `json:"name"`
		Major  string `json:"major"`
		Active bool   `json:"active"`
	}
	out := make([]cand, 0, maxGroupCandidates)
	for _, r := range rows {
		if inGroup[r.ID] || len(out) == maxGroupCandidates {
			continue
		}
		out = append(out, cand{ID: r.ID.String(), ExamNo: r.ExamNo, Name: r.Name, Major: r.MajorName, Active: r.IsActive})
	}
	more := total > int64(len(rows)) || len(out) == maxGroupCandidates
	return c.JSON(fiber.Map{"students": out, "more": more})
}

// handleGroupImportCheck mencocokkan nomor ujian tempelan dengan data peserta
// dan mengembalikan panel centang (HTML) untuk langkah 2 modal Impor.
func (a *App) handleGroupImportCheck(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	_, _, _, csrf, ok := a.masterCtx(c, "group")
	if !ok {
		return fiber.ErrUnauthorized
	}
	name, err := a.groupNameByID(c, id)
	if err != nil {
		return err
	}
	if name == "" {
		return fiber.ErrNotFound
	}
	nos, dup := splitExamNos(c.FormValue("raw"))
	if len(nos) == 0 {
		return modalFail(c, "Tempel minimal satu nomor ujian.")
	}
	if len(nos) > maxPasteNos {
		return modalFail(c, "Maksimal "+strconv.Itoa(maxPasteNos)+" nomor ujian sekali tempel.")
	}
	found, err := a.students.BriefByExamNo(c.UserContext(), nos)
	if err != nil {
		return err
	}
	members, err := a.master.GroupMembers(c.UserContext(), id)
	if err != nil {
		return err
	}
	inGroup := make(map[uuid.UUID]bool, len(members))
	for _, m := range members {
		inGroup[m.ID] = true
	}
	v := buildMemberCheck(nos, found, inGroup, nil)
	v.Action, v.HereText, v.Duplicates = paths.Admin+"/group/"+id.String()+"/anggota", "sudah anggota", dup
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MemberCheckPanel(v, csrf))
}

// buildMemberCheck menyusun hasil cek nomor ujian menurut urutan tempelan.
// here berisi peserta yang sudah ada di tujuan, from nama ruang asal peserta
// yang akan dipindah.
func buildMemberCheck(nos []string, found map[string]service.StudentBrief, here map[uuid.UUID]bool, from map[uuid.UUID]string) web.MemberCheckView {
	var v web.MemberCheckView
	for _, n := range nos {
		b, ok := found[n]
		if !ok {
			v.Missing = append(v.Missing, n)
			continue
		}
		row := web.MemberCheckRow{ID: b.ID.String(), ExamNo: b.ExamNo, Name: b.Name, Major: b.MajorName, Active: b.IsActive}
		switch {
		case here[b.ID]:
			row.Member = true
			v.AlreadyMember++
		case from[b.ID] != "":
			row.From = from[b.ID]
			v.Moved++
		default:
			v.New++
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}
