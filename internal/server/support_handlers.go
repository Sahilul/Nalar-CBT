package server

import (
	"errors"
	"nalar/internal/paths"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerSupportRoutes(admin fiber.Router) {
	g := admin.Group("/banksoal/:id/referensi", authmw.RequirePerm("soal.view"))
	g.Get("/", a.handleSupportList)
	g.Get("/baru", authmw.RequirePerm("soal.create"), a.handleSupportNew)
	g.Post("/baru", authmw.RequirePerm("soal.create"), a.handleSupportCreate)
	g.Get("/:sid/edit", authmw.RequirePerm("soal.update"), a.handleSupportEdit)
	g.Post("/:sid/edit", authmw.RequirePerm("soal.update"), a.handleSupportUpdate)
	g.Post("/hapus", authmw.RequirePerm("soal.delete"), a.handleSupportDelete)
}

func (a *App) handleSupportList(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	bank, err := a.bankByID(c, bankID, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return fiber.ErrUnauthorized
	}
	items, err := a.supports.List(c.UserContext(), bankID)
	if err != nil {
		a.log.Error("support list", "err", err)
		return err
	}
	rows := make([]web.SupportRowView, 0, len(items))
	for _, s := range items {
		used, err := a.supports.UsedCount(c.UserContext(), s.ID)
		if err != nil {
			a.log.Error("support used count", "err", err)
			return err
		}
		rows = append(rows, web.SupportRowView{
			ID:        s.ID.String(),
			Code:      s.Code,
			Kind:      s.Kind,
			KindLabel: web.SupportKindLabel(s.Kind),
			Name:      s.Name,
			Preview:   supportPreview(s),
			MediaID:   s.MediaID,
			UsedCount: used,
		})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.SupportListPage(sess, groups, can, bankID.String(), bank.Name, rows,
		c.Query("ok"), c.Query("err"), csrf))
}

func (a *App) handleSupportNew(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	bank, err := a.bankByID(c, bankID, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	view := &web.SupportFormView{
		BankID:   bankID.String(),
		BankName: bank.Name,
		Kind:     service.SupportKindText,
	}
	return a.renderSupportForm(c, view, "")
}

func (a *App) handleSupportCreate(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	bank, accErr := a.bankByID(c, bankID, service.BankWrite)
	if bank == nil {
		return bankPageErr(accErr)
	}
	in, view := supportInputFrom(c)
	view.BankID = bankID.String()
	view.BankName = bank.Name
	if accErr != nil {
		return a.renderSupportForm(c, view, bankErrMsg(accErr))
	}
	id, err := a.supports.Create(c.UserContext(), bankID, in)
	if err != nil {
		return a.renderSupportForm(c, view, supportErrMsg(err))
	}
	a.audit(c, "support.create", id.String(), map[string]any{"bank": bankID.String(), "kind": in.Kind})
	return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?ok="+url.QueryEscape("Referensi ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleSupportEdit(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	sid, err := uuid.Parse(c.Params("sid"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "referensi tidak ditemukan")
	}
	bank, err := a.bankByID(c, bankID, service.BankRead)
	if err != nil {
		return bankPageErr(err)
	}
	sp, err := a.supports.Get(c.UserContext(), sid)
	if err != nil {
		return a.supportNotFound(err)
	}
	if sp.BankID != bankID {
		return fiber.NewError(fiber.StatusNotFound, "referensi tidak ditemukan")
	}
	view := &web.SupportFormView{
		ID:       sp.ID.String(),
		BankID:   bankID.String(),
		BankName: bank.Name,
		Code:     sp.Code,
		Kind:     sp.Kind,
		Name:     sp.Name,
		Content:  sp.Content,
		MediaID:  sp.MediaID,
	}
	return a.renderSupportForm(c, view, "")
}

func (a *App) handleSupportUpdate(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	sid, err := uuid.Parse(c.Params("sid"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "referensi tidak ditemukan")
	}
	bank, accErr := a.bankByID(c, bankID, service.BankWrite)
	if bank == nil {
		return bankPageErr(accErr)
	}
	in, view := supportInputFrom(c)
	view.ID = sid.String()
	view.BankID = bankID.String()
	view.BankName = bank.Name
	if accErr != nil {
		return a.renderSupportForm(c, view, bankErrMsg(accErr))
	}
	if err := a.supports.Update(c.UserContext(), bankID, sid, in); err != nil {
		return a.renderSupportForm(c, view, supportErrMsg(err))
	}
	a.audit(c, "support.update", sid.String(), map[string]any{"bank": bankID.String()})
	return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?ok="+url.QueryEscape("Referensi diperbarui"), fiber.StatusSeeOther)
}

func (a *App) handleSupportDelete(c *fiber.Ctx) error {
	bankID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "bank soal tidak ditemukan")
	}
	if _, err := a.bankByID(c, bankID, service.BankWrite); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return bankPageErr(err)
		}
		return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?err="+url.QueryEscape(bankErrMsg(err)), fiber.StatusSeeOther)
	}
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?err="+url.QueryEscape("Tidak ada referensi dipilih"), fiber.StatusSeeOther)
	}
	if err := a.supports.Delete(c.UserContext(), bankID, ids); err != nil {
		return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?err="+url.QueryEscape(supportErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "support.delete", "", map[string]any{"bank": bankID.String(), "count": len(ids)})
	return c.Redirect(paths.Admin+"/banksoal/"+bankID.String()+"/referensi?ok="+url.QueryEscape("Referensi dihapus"), fiber.StatusSeeOther)
}

func (a *App) renderSupportForm(c *fiber.Ctx, s *web.SupportFormView, errMsg string) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "banksoal")
	if !ok {
		return fiber.ErrUnauthorized
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.SupportFormPage(sess, groups, can, s, web.SupportKindOptions(s.Kind), errMsg, csrf))
}

func supportInputFrom(c *fiber.Ctx) (service.SupportInput, *web.SupportFormView) {
	in := service.SupportInput{
		Code:    strings.TrimSpace(c.FormValue("code")),
		Kind:    strings.TrimSpace(c.FormValue("kind")),
		Name:    strings.TrimSpace(c.FormValue("name")),
		Content: strings.TrimSpace(c.FormValue("content")),
		MediaID: strings.TrimSpace(c.FormValue("media_id")),
	}
	view := &web.SupportFormView{
		Code:    in.Code,
		Kind:    in.Kind,
		Name:    in.Name,
		Content: in.Content,
		MediaID: in.MediaID,
	}
	return in, view
}

func supportPreview(s service.Support) string {
	if s.Kind == service.SupportKindText {
		text := stripHTML(s.Content)
		if len(text) > 100 {
			text = text[:100] + "..."
		}
		return text
	}
	if s.MediaID != "" {
		return "media " + s.MediaID
	}
	return ""
}

func (a *App) supportNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "referensi tidak ditemukan")
	}
	return err
}

func supportErrMsg(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, service.ErrNotFound) {
		return "Referensi tidak ditemukan"
	}
	if msg, ok := strings.CutPrefix(err.Error(), service.ErrValidation.Error()+": "); ok {
		return msg
	}
	if errors.Is(err, service.ErrValidation) {
		return "Data referensi tidak valid"
	}
	return "Gagal menyimpan referensi"
}
