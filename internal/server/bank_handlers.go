package server

import (
	"errors"
	"fmt"
	"nalar/internal/paths"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/question"
	authmw "nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerBankRoutes(admin fiber.Router) {
	g := admin.Group("/banksoal", authmw.RequirePerm("bank.view"))

	g.Get("/", a.handleBankList)
	g.Get("/baru", authmw.RequirePerm("bank.create"), a.handleBankNew)
	g.Post("/baru", authmw.RequirePerm("bank.create"), a.handleBankCreate)
	g.Get("/:id/edit", authmw.RequirePerm("bank.update"), a.handleBankEdit)
	g.Post("/:id/edit", authmw.RequirePerm("bank.update"), a.handleBankUpdate)
	g.Post("/hapus", authmw.RequirePerm("bank.delete"), a.handleBankDelete)
	g.Post("/:id/kunci", authmw.RequirePerm("bank.key"), a.handleBankLock)
	g.Post("/:id/duplikat", authmw.RequirePerm("bank.duplicate"), a.handleBankDuplicate)
	g.Post("/:id/transfer", authmw.RequirePerm("bank.update"), a.handleBankTransfer)
	g.Get("/:id/cetak", a.handleBankPrint)
}

func (a *App) handleBankList(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return nil
	}
	q := c.Query("q")
	f := service.BankFilter{Q: q, SubjectID: uuidQuery(c, "subject_id"), AuthorID: uuidQuery(c, "author_id")}
	isGuru := sess.RoleCode == "guru"
	if isGuru {
		f.AuthorID = currentUserID(c)
	}
	banks, err := a.banks.List(c.UserContext(), f)
	if err != nil {
		a.log.Error("bank list", "err", err)
		return err
	}
	rows := make([]web.TableRow, 0, len(banks))
	for _, b := range banks {
		status := "Terbuka"
		if b.IsLocked {
			status = "Terkunci"
		}
		rows = append(rows, web.TableRow{
			ID: b.ID.String(),
			Cells: map[string]string{
				"code":    b.Code,
				"name":    b.Name,
				"subject": b.SubjectName,
				"author":  b.AuthorName,
				"limits":  fmt.Sprintf("%d", b.LimitCount),
				"status":  status,
			},
			Badge: map[string]string{"status": status},
			Comps: map[string]templ.Component{"name": web.NameSubCell(b.Name, b.SubjectName)},
		})
	}
	total := len(rows)
	rows, page, per := pageTableRows(c, rows)
	cfg := web.TableConfig{
		Title:             "Banksoal",
		BasePath:          paths.Admin + "/banksoal",
		CreateURL:         paths.Admin + "/banksoal/baru",
		CreatePerm:        "bank.create",
		CreateTitle:       "Tambah bank soal",
		Note:              "Bank yang dipakai jadwal tidak bisa dihapus. Bank terkunci masih bisa dilihat, tetapi soalnya tidak bisa diubah.",
		Columns:           bankColumns(),
		Rows:              rows,
		Actions:           bankActions(),
		Selectable:        can("bank.delete"),
		BulkActions:       []web.TableAction{{Label: "Hapus", Method: "POST", Perm: "bank.delete", Danger: true}},
		Query:             q,
		Page:              page,
		PerPage:           per,
		PerPageChoice:     true,
		Total:             int64(total),
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada bank soal",
		EmptyHint:         "Buat bank soal, tentukan jumlah soal per tipe, lalu isi soalnya satu per satu atau lewat Word.",
		SearchPlaceholder: "Cari kode atau nama",
		Uploads: []web.TableUpload{
			{Label: "Pulihkan backup", URL: paths.Admin + "/backup/bank/restore", Perm: "bank.backup", Accept: ".zip", Redirect: paths.Admin + "/banksoal/{bank_id}/soal"},
		},
		Filters: []web.TableFilter{
			{Name: "subject_id", Label: "matpel", Value: f.SubjectID, Options: a.subjectFilterOpts(c)},
		},
	}
	if !isGuru {
		cfg.Filters = append(cfg.Filters, web.TableFilter{Name: "author_id", Label: "pembuat", Value: f.AuthorID, Options: a.authorFilterOpts(c)})
	}
	return renderHTML(c, web.BankListPage(sess, groups, can, cfg))
}

func bankColumns() []web.TableColumn {
	return []web.TableColumn{
		{Key: "code", Label: "Kode", Mono: true, Nowrap: true},
		{Key: "name", Label: "Nama"},
		{Key: "author", Label: "Pembuat", Wide: true},
		{Key: "limits", Label: "Tipe soal", Align: "right", Wide: true},
		{Key: "status", Label: "Status", Wide: true},
	}
}

func bankActions() []web.TableAction {
	return []web.TableAction{
		{Label: "Soal", Href: paths.Admin + "/banksoal/{id}/soal", Perm: "soal.view"},
		{Label: "Ubah", Href: paths.Admin + "/banksoal/{id}/edit", Perm: "bank.update"},
		{Label: "Kunci", Href: paths.Admin + "/banksoal/{id}/kunci", Method: "POST", Perm: "bank.key", When: func(r web.TableRow) bool { return r.Cells["status"] == "Terbuka" }},
		{Label: "Buka kunci", Href: paths.Admin + "/banksoal/{id}/kunci", Method: "POST", Perm: "bank.key", When: func(r web.TableRow) bool { return r.Cells["status"] == "Terkunci" }},
		{Label: "Duplikat", Href: paths.Admin + "/banksoal/{id}/duplikat", Method: "POST", Perm: "bank.duplicate"},
	}
}

func (a *App) handleBankNew(c *fiber.Ctx) error {
	return a.renderBankForm(c, &web.BankFormView{}, "")
}

func (a *App) handleBankCreate(c *fiber.Ctx) error {
	in := bankInputFrom(c)
	authorID, err := uuid.Parse(currentUserID(c))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "sesi tidak valid")
	}
	id, err := a.banks.Create(c.UserContext(), authorID, in)
	if err != nil {
		a.log.Error("bank create", "err", err)
		return a.renderBankForm(c, bankViewFrom(in, ""), bankErrMsg(err))
	}
	a.audit(c, "bank.create", id.String(), map[string]any{"code": in.Code})
	return c.Redirect(paths.Admin+"/banksoal?ok="+url.QueryEscape("Bank soal ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleBankEdit(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	v := bankViewFromService(b)
	v.Flash = c.Query("ok")
	users, _, err := a.users.List(c.UserContext(), "", "", 1, 200)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.IsActive {
			v.Owners = append(v.Owners, web.SelectOption{Value: u.ID.String(), Label: u.Name + " (" + u.Username + ")", Selected: u.ID.String() == v.AuthorID})
		}
	}
	return a.renderBankForm(c, v, c.Query("err"))
}

func (a *App) handleBankUpdate(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankWrite)
	if err != nil {
		if b == nil {
			return bankPageErr(err)
		}
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	id := b.ID
	in := bankInputFrom(c)
	if err := a.banks.Update(c.UserContext(), id, in); err != nil {
		return a.renderBankForm(c, bankViewFrom(in, id.String()), bankErrMsg(err))
	}
	a.audit(c, "bank.update", id.String(), map[string]any{"code": in.Code})
	return c.Redirect(paths.Admin+"/banksoal?ok="+url.QueryEscape("Bank soal diperbarui"), fiber.StatusSeeOther)
}

func (a *App) handleBankDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape("Tidak ada bank soal dipilih"), fiber.StatusSeeOther)
	}
	actor := bankActor(c)
	for _, id := range ids {
		b, err := a.banks.Get(c.UserContext(), id)
		if err == nil {
			err = service.CheckAccess(b, actor, service.BankWrite)
		}
		if err != nil {
			msg := bankErrMsg(err)
			if b != nil {
				msg = b.Code + ": " + msg
			}
			return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(msg), fiber.StatusSeeOther)
		}
	}
	if err := a.banks.Delete(c.UserContext(), ids); err != nil {
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "bank.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/banksoal?ok="+url.QueryEscape("Bank soal dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleBankLock(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankManage)
	if err != nil {
		if b == nil {
			return bankPageErr(err)
		}
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	id := b.ID
	if err := a.banks.SetLocked(c.UserContext(), id, !b.IsLocked); err != nil {
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	msg := "Bank soal dikunci"
	if b.IsLocked {
		msg = "Kunci bank soal dibuka"
	}
	a.audit(c, "bank.key", id.String(), map[string]any{"locked": !b.IsLocked})
	return c.Redirect(paths.Admin+"/banksoal?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func (a *App) handleBankDuplicate(c *fiber.Ctx) error {
	b, err := a.bankFor(c, service.BankRead)
	if err != nil {
		if b == nil {
			return bankPageErr(err)
		}
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	id := b.ID
	authorID, err := uuid.Parse(currentUserID(c))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "sesi tidak valid")
	}
	newID, err := a.banks.Duplicate(c.UserContext(), id, authorID)
	if err != nil {
		return c.Redirect(paths.Admin+"/banksoal?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "bank.duplicate", newID.String(), map[string]any{"source": id.String()})
	return c.Redirect(paths.Admin+"/banksoal?ok="+url.QueryEscape("Bank soal diduplikasi"), fiber.StatusSeeOther)
}

func (a *App) renderBankForm(c *fiber.Ctx, b *web.BankFormView, errMsg string) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return nil
	}
	subjects, _, err := a.master.Subjects(c.UserContext(), "", 1, 200)
	if err != nil {
		return err
	}
	opts := make([]web.SelectOption, 0, len(subjects))
	for _, s := range subjects {
		opts = append(opts, web.SelectOption{Value: s.ID.String(), Label: s.Name, Selected: s.ID.String() == b.SubjectID})
	}
	return renderHTML(c, web.BankFormPage(sess, groups, can, b, opts, bankLimitOptions(b), errMsg, csrf))
}

func bankLimitOptions(b *web.BankFormView) []web.BankLimitOption {
	existing := map[int16]web.BankLimitView{}
	for _, l := range b.Limits {
		existing[l.QuestionType] = l
	}
	out := make([]web.BankLimitOption, 0, len(questionTypeNames))
	for _, qt := range question.AllTypes() {
		t := int16(qt)
		o := web.BankLimitOption{QuestionType: t, TypeName: questionTypeNames[t], Weight: "0"}
		if hasOptionCount(t) {
			o.OptionCount = service.DefaultOptionCount
		}
		if l, ok := existing[t]; ok {
			o.MaxQuestions = l.MaxQuestions
			o.Weight = l.Weight
			if hasOptionCount(t) && l.OptionCount > 0 {
				o.OptionCount = l.OptionCount
			}
		}
		out = append(out, o)
	}
	return out
}

// hasOptionCount: hanya PG dan PGX yang punya jumlah pilihan bawaan.
func hasOptionCount(t int16) bool {
	return t == int16(question.TypeSingleChoice) || t == int16(question.TypeMultipleChoice)
}

func bankInputFrom(c *fiber.Ctx) service.BankInput {
	seq, _ := strconv.ParseInt(c.FormValue("sequence"), 10, 32)
	in := service.BankInput{
		Code:        strings.TrimSpace(c.FormValue("code")),
		Name:        strings.TrimSpace(c.FormValue("name")),
		SubjectID:   strings.TrimSpace(c.FormValue("subject_id")),
		Sequence:    int32(seq), //nolint:gosec // nilai dibatasi ParseInt 32 bit
		Description: strings.TrimSpace(c.FormValue("description")),
	}
	for _, qt := range question.AllTypes() {
		t := int16(qt)
		maxQ, _ := strconv.ParseInt(c.FormValue(fmt.Sprintf("max_%d", t)), 10, 32)
		weight, _ := strconv.ParseFloat(c.FormValue(fmt.Sprintf("weight_%d", t)), 64)
		if maxQ <= 0 && weight <= 0 {
			continue
		}
		opts, _ := strconv.ParseInt(c.FormValue(fmt.Sprintf("options_%d", t)), 10, 16)
		in.Limits = append(in.Limits, service.BankLimit{
			QuestionType: t,
			MaxQuestions: int32(maxQ), //nolint:gosec // nilai dibatasi ParseInt 32 bit
			Weight:       weight,
			OptionCount:  int16(opts),
		})
	}
	return in
}

func bankViewFrom(in service.BankInput, id string) *web.BankFormView {
	v := &web.BankFormView{
		ID:          id,
		Code:        in.Code,
		Name:        in.Name,
		SubjectID:   in.SubjectID,
		Sequence:    in.Sequence,
		Description: in.Description,
	}
	for _, l := range in.Limits {
		v.Limits = append(v.Limits, web.BankLimitView{
			QuestionType: l.QuestionType,
			TypeName:     questionTypeNames[l.QuestionType],
			MaxQuestions: l.MaxQuestions,
			Weight:       strconv.FormatFloat(l.Weight, 'f', -1, 64),
			OptionCount:  l.OptionCount,
		})
	}
	return v
}

func bankViewFromService(b *service.QuestionBank) *web.BankFormView {
	v := &web.BankFormView{
		ID:          b.ID.String(),
		Code:        b.Code,
		Name:        b.Name,
		SubjectID:   b.SubjectID.String(),
		Sequence:    b.Sequence,
		Description: b.Description,
		AuthorID:    b.AuthorID.String(),
	}
	for _, l := range b.Limits {
		v.Limits = append(v.Limits, web.BankLimitView{
			QuestionType: l.QuestionType,
			TypeName:     questionTypeNames[l.QuestionType],
			MaxQuestions: l.MaxQuestions,
			Weight:       strconv.FormatFloat(l.Weight, 'f', -1, 64),
			OptionCount:  l.OptionCount,
		})
	}
	return v
}

// currentUserID mengembalikan ID pengguna dari sesi aktif.
func currentUserID(c *fiber.Ctx) string {
	if sess, ok := authmw.SessionFrom(c); ok {
		return sess.UserID
	}
	return ""
}

// bankActor mengembalikan pengguna sesi sebagai pelaku akses bank soal.
// Peran guru hanya boleh bank miliknya sendiri.
func bankActor(c *fiber.Ctx) service.BankActor {
	sess, _ := authmw.SessionFrom(c)
	uid, _ := uuid.Parse(sess.UserID)
	return service.BankActor{UserID: uid, OwnOnly: sess.RoleCode == "guru"}
}

// bankFor memuat bank dari parameter :id lalu memeriksa akses op. Bank
// dikembalikan juga saat akses ditolak (nil bila tidak ditemukan).
func (a *App) bankFor(c *fiber.Ctx, op service.BankOp) (*service.QuestionBank, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return nil, service.ErrNotFound
	}
	return a.bankByID(c, id, op)
}

// bankByID seperti bankFor dengan ID bank dari tempat lain (query, form).
func (a *App) bankByID(c *fiber.Ctx, id uuid.UUID, op service.BankOp) (*service.QuestionBank, error) {
	b, err := a.banks.Get(c.UserContext(), id)
	if err != nil {
		return nil, err
	}
	return b, service.CheckAccess(b, bankActor(c), op)
}

// bankPageErr mengubah galat akses bank menjadi galat halaman.
func bankPageErr(err error) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	case errors.Is(err, service.ErrBankNotOwner):
		return fiber.NewError(fiber.StatusForbidden, bankErrMsg(err))
	case errors.Is(err, service.ErrBankLocked):
		return fiber.NewError(fiber.StatusConflict, bankErrMsg(err))
	}
	return err
}

func (a *App) bankNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	return err
}

func bankErrMsg(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, service.ErrNotFound):
		return "Bank soal tidak ditemukan"
	case errors.Is(err, service.ErrBankNotOwner):
		return "Bank soal ini milik guru lain. Hanya pembuatnya atau admin yang bisa mengubahnya"
	case errors.Is(err, service.ErrBankLocked):
		return "Bank soal terkunci. Buka kuncinya dulu di daftar bank soal, lalu ubah isinya"
	case errors.Is(err, service.ErrBankInUse):
		_, codes, _ := strings.Cut(err.Error(), ": ")
		return "Bank soal tidak bisa dihapus karena sudah dipakai jadwal ujian (" + codes + "). Lepaskan dari jadwal dulu, atau kunci bank ini supaya tidak berubah"
	case errors.Is(err, service.ErrQuestionAnswered):
		return "Soal ini sudah dijawab peserta, jadi tidak bisa dihapus karena nilai dan koreksinya ikut hilang. Ubah isinya bila perlu"
	case errors.Is(err, service.ErrValidation):
		// Pesan spesifik dari service ("ErrValidation: alasan") ditampilkan.
		if msg, ok := strings.CutPrefix(err.Error(), service.ErrValidation.Error()+": "); ok && msg != "" {
			return strings.ToUpper(msg[:1]) + msg[1:] + "."
		}
		return "Data tidak valid"
	}
	if service.IsUniqueViolation(err) {
		return "Kode bank soal sudah dipakai"
	}
	return "Gagal menyimpan bank soal"
}
