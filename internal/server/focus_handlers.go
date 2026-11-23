package server

import (
	"github.com/gofiber/fiber/v2"

	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerFocusRoutes(admin fiber.Router) {
	admin.Get("/fokus", a.handleFocus)
}

func (a *App) handleFocus(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "fokus")
	if !ok {
		return fiber.ErrUnauthorized
	}
	if sess.RoleCode != "guru" && sess.RoleCode != "admin" {
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		c.Status(fiber.StatusForbidden)
		return renderHTML(c, web.ForbiddenAdminPage(sess, groups, can, "Mode Fokus hanya untuk pengampu"))
	}
	f := service.BankFilter{}
	if sess.RoleCode == "guru" {
		f.AuthorID = currentUserID(c)
	}
	banks, err := a.banks.List(c.UserContext(), f)
	if err != nil {
		a.log.Error("focus list", "err", err)
		return err
	}
	out := make([]web.FocusBankView, 0, len(banks))
	for _, b := range banks {
		counts, err := a.questions.CountByType(c.UserContext(), b.ID)
		if err != nil {
			a.log.Error("focus count", "err", err)
			return err
		}
		var total int64
		for _, n := range counts {
			total += n
		}
		out = append(out, web.FocusBankView{
			ID:          b.ID.String(),
			Code:        b.Code,
			Name:        b.Name,
			SubjectName: b.SubjectName,
			QuestionCnt: total,
			IsLocked:    b.IsLocked,
		})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.FocusPage(sess, groups, can, out, c.Query("ok"), c.Query("err"), csrf))
}
