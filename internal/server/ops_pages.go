package server

import (
	"net/url"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerOpsPages mendaftarkan halaman HTML operasi ujian. Data halaman
// dimuat static/pages.js dari API JSON yang sudah ada.
func (a *App) registerOpsPages(admin fiber.Router) {
	admin.Get("/token", a.adminPage("token.view", "token", func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error {
		st, err := a.tokens.State(c.UserContext())
		if err != nil {
			return err
		}
		d := tokenPageData(st)
		if err := a.tokenHistory(c, st, &d); err != nil {
			return err
		}
		return renderHTML(c, web.TokenPage(sess, groups, can, d, c.Query("ok"), c.Query("err"), a.csrfOf(c)))
	}))
	admin.Get("/token/aktif.json", authmw.RequirePerm("token.view"), a.handleTokenState)
	admin.Post("/token/baru", authmw.RequirePerm("token.create"), a.handleTokenCreate)
	admin.Post("/token/cabut", authmw.RequirePerm("token.delete"), a.handleTokenRevoke)

	// Halaman Ujian peserta dan Login peserta digabung ke Monitor (2026-12-03).
	for _, old := range []string{"/ujian-peserta", "/login-peserta"} {
		admin.Get(old, func(c *fiber.Ctx) error { return c.Redirect(paths.Admin+"/monitor", fiber.StatusMovedPermanently) })
	}

	pages := []struct {
		path, perm, kind, title, sub string
		schedules, events            bool
		perms                        []string
	}{
		{"/monitor", "monitor.view", "monitor", "Monitor peserta", "", true, false, []string{"monitor.reset", "monitor.finish", "jadwal.pause", "jadwal.update"}},
		{"/koreksi", "koreksi.view", "koreksi", "Koreksi", "", true, false, []string{"koreksi.save", "setting.ai"}},
		{"/hasil", "hasil.view", "hasil", "Hasil ujian", "", true, false, []string{"hasil.detail", "koreksi.view", "koreksi.save"}},
		{"/summary", "summary.view", "summary", "Analisis soal", "", false, false, []string{"summary.generate"}},
		{"/ledger", "ledger.view", "ledger", "Ledger nilai", "Rekap nilai peserta di semua jadwal dalam satu event.", false, true, nil},
		{"/setting", "setting.view", "setting", "Sekolah", "", false, false, []string{"setting.update"}},
		{"/setting/tampilan", "setting.view", "setting-tampilan", "Tampilan ujian", "", false, false, []string{"setting.update"}},
		{"/setting/aturan", "setting.view", "setting-aturan", "Aturan ujian", "Berlaku untuk semua jadwal.", false, false, []string{"setting.update"}},
		{"/setting/perangkat", "setting.device", "setting-perangkat", "Perangkat siswa", "", false, false, nil},
		{"/setting/koreksi-ai", "setting.ai", "setting-ai", "Koreksi AI", "", false, false, nil},
		{"/setting/shortcut-beranda", "setting.shortcut", "setting-shortcut", "Shortcut beranda", "Tautan cepat di Beranda. Tiap peran punya daftarnya sendiri.", false, false, nil},
		{"/setting/backup", "setting.backup", "setting-backup", "Backup dan data", "", false, false, nil},
	}
	for _, p := range pages {
		p := p
		admin.Get(p.path, a.adminPage(p.perm, p.kind, func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error {
			op := web.OpsPage{Kind: p.kind, Title: p.title, Subtitle: p.sub, CSRF: a.csrfOf(c), Perms: map[string]bool{}}
			for _, perm := range p.perms {
				op.Perms[perm] = can(perm)
			}
			ctx := c.UserContext()
			switch p.kind {
			case "setting", "setting-tampilan", "setting-aturan":
				items, err := a.settings.All(ctx)
				if err != nil {
					return err
				}
				op.Settings = map[string]string{}
				for _, it := range items {
					op.Settings[it.Key] = it.Value
					if !web.KnownSetting(it.Key) {
						op.SettingExtra = append(op.SettingExtra, web.SettingExtra{Key: it.Key, Label: it.Label, Value: it.Value, Help: it.Help})
					}
				}
			case "setting-perangkat":
				op.ExamURL = a.examURL(c)
			case "setting-shortcut":
				op.Menu = groups
			case "setting-ai":
				v, err := a.aiView(c)
				if err != nil {
					return err
				}
				op.AI = v
			}
			if p.schedules {
				list, err := a.events.ListSchedules(ctx, "")
				if err != nil {
					return err
				}
				for _, s := range list {
					label := s.Name
					if s.EventName != "" {
						label += ", " + s.EventName
					}
					if s.SessionName != "" {
						label += ", " + s.SessionName
					}
					op.Schedules = append(op.Schedules, web.SelectOption{Value: s.ID.String(), Label: label})
				}
			}
			if p.kind == "monitor" || p.kind == "hasil" || p.kind == "ledger" {
				op.Majors = a.majorFilterOpts(c)
				op.Groups = a.groupFilterOpts(c)
				// Ruang di Monitor disaring dari kolom ruang peserta (pages.js).
				if p.kind != "monitor" {
					op.Rooms = a.roomFilterOpts(c, "")
				}
			}
			if p.events {
				list, err := a.events.ListEvents(ctx, "")
				if err != nil {
					return err
				}
				for _, e := range list {
					op.Events = append(op.Events, web.SelectOption{Value: e.ID.String(), Label: e.Name})
				}
			}
			return renderHTML(c, web.OpsAdminPage(sess, groups, can, op))
		}))
	}
}

func (a *App) csrfOf(c *fiber.Ctx) string {
	if sess, ok := authmw.SessionFrom(c); ok {
		return sess.CSRFToken
	}
	return ""
}

// clockText memformat jam token untuk halaman Token (08.15).
func clockText(t time.Time) string { return t.Local().Format("15.04") }

// tokenPageData mengisi token aktif dan hitung mundurnya, tanpa riwayat.
func tokenPageData(st service.TokenState) web.TokenPageData {
	d := web.TokenPageData{IntervalMin: st.IntervalMin}
	if st.Active != nil {
		d.Active = st.Active.Value
		if st.NextAt != nil {
			d.NextAtISO = st.NextAt.UTC().Format(time.RFC3339)
			d.NextAtText = clockText(*st.NextAt)
		}
	}
	if st.Previous != nil && st.GraceUntil != nil {
		d.Previous, d.GraceText = st.Previous.Value, clockText(*st.GraceUntil)
	}
	return d
}

// tokenHistory mengisi satu halaman riwayat token.
func (a *App) tokenHistory(c *fiber.Ctx, st service.TokenState, d *web.TokenPageData) error {
	d.Page, _ = strconv.Atoi(c.Query("page", "1"))
	d.Page, d.PerPage = max(d.Page, 1), web.ParsePerPage(c.Query("per"), 25)
	logs, total, err := a.tokens.History(c.UserContext(), int32(d.PerPage), pageOffset(d.Page, d.PerPage)) //nolint:gosec // dibatasi ParsePerPage
	if err != nil {
		return err
	}
	d.Total = total
	for _, l := range logs {
		row := web.TokenLogRow{Token: l.Value, Kind: l.Kind, CreatedBy: l.CreatedByName, Status: l.Status, UsedCount: l.UsedCount,
			StartsAt: web.WaktuRingkas(l.StartsAt), EndsAt: "-"}
		if row.CreatedBy == "" {
			row.CreatedBy = "Sistem"
			if l.Kind == "auto" {
				row.CreatedBy = "Otomatis"
			}
		}
		switch {
		case l.Status == "aktif" && st.NextAt != nil:
			row.EndsAt = web.WaktuRingkas(*st.NextAt)
		case l.RevokedAt != nil:
			row.EndsAt = web.WaktuRingkas(*l.RevokedAt)
		case l.ReplacedAt != nil:
			row.EndsAt = web.WaktuRingkas(*l.ReplacedAt)
		case l.EndsAt != nil:
			row.EndsAt = web.WaktuRingkas(*l.EndsAt)
		}
		d.Logs = append(d.Logs, row)
	}
	return nil
}

// handleTokenState: token aktif untuk hitung mundur di halaman Token.
func (a *App) handleTokenState(c *fiber.Ctx) error {
	st, err := a.tokens.State(c.UserContext())
	if err != nil {
		return err
	}
	d := tokenPageData(st)
	return c.JSON(fiber.Map{
		"active":      d.Active,
		"interval":    d.IntervalMin,
		"next_at":     d.NextAtISO,
		"next_text":   d.NextAtText,
		"previous":    d.Previous,
		"grace_text":  d.GraceText,
		"server_time": time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *App) handleTokenCreate(c *fiber.Ctx) error {
	by, _ := uuid.Parse(currentUserID(c))
	t, err := a.tokens.Create(c.UserContext(), by)
	if err != nil {
		a.log.Error("buat token", "err", err)
		return c.Redirect(paths.Admin+"/token?err="+url.QueryEscape("Gagal membuat token. Coba lagi."), fiber.StatusSeeOther)
	}
	a.audit(c, "token.create", "", map[string]any{"token": t.Value})
	msg := "Token baru: " + t.Value + "."
	if st, err := a.tokens.State(c.UserContext()); err == nil && st.Previous != nil {
		msg += " Token sebelumnya masih diterima sampai pukul " + clockText(*st.GraceUntil) + "."
	}
	return c.Redirect(paths.Admin+"/token?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func (a *App) handleTokenRevoke(c *fiber.Ctx) error {
	if err := a.tokens.Revoke(c.UserContext()); err != nil {
		a.log.Error("cabut token", "err", err)
		return c.Redirect(paths.Admin+"/token?err="+url.QueryEscape("Gagal mencabut token. Coba lagi."), fiber.StatusSeeOther)
	}
	a.audit(c, "token.revoke", "", nil)
	return c.Redirect(paths.Admin+"/token?ok="+url.QueryEscape("Token dicabut. Buat token baru supaya jadwal yang wajib token bisa dimulai lagi."), fiber.StatusSeeOther)
}
