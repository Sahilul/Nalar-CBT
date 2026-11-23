package server

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

// registerOpsPages mendaftarkan halaman HTML operasi ujian. Data halaman
// dimuat static/pages.js dari API JSON yang sudah ada.
func (a *App) registerOpsPages(admin fiber.Router) {
	admin.Get("/token", a.adminPage("token.view", "token", func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error {
		list, err := a.events.ListSchedules(c.UserContext(), "")
		if err != nil {
			return err
		}
		now := time.Now()
		rows := make([]web.TokenRow, 0, len(list))
		for _, s := range list {
			r := web.TokenRow{
				ID: s.ID.String(), Name: s.Name, Event: s.EventName,
				Session: s.SessionName, Room: s.RoomName, Token: s.Token, Active: s.IsActive,
			}
			if s.TokenExpiresAt != nil {
				r.ExpiresAt = s.TokenExpiresAt.Local().Format("02/01/2006 15:04")
				r.Expired = s.TokenExpiresAt.Before(now)
			}
			rows = append(rows, r)
		}
		d := web.TokenPageData{Rows: rows, TTLText: ttlText(a.settings.GetInt(c.UserContext(), "security.token_ttl"))}
		logs, err := a.events.RecentTokens(c.UserContext(), 20)
		if err != nil {
			return err
		}
		for _, l := range logs {
			st := "aktif"
			switch {
			case l.RevokedAt != nil:
				st = "dicabut"
			case l.ExpiresAt.Before(now):
				st = "kedaluwarsa"
			}
			d.Logs = append(d.Logs, web.TokenLogRow{
				Schedule: l.ScheduleName, Token: l.Token, CreatedBy: l.CreatedBy,
				CreatedAt: l.CreatedAt.Local().Format("02/01/2006 15:04"),
				ExpiresAt: l.ExpiresAt.Local().Format("02/01/2006 15:04"),
				Status:    st, UsedCount: l.UsedCount,
			})
		}
		return renderHTML(c, web.TokenPage(sess, groups, can, d, c.Query("ok"), c.Query("err"), a.csrfOf(c)))
	}))

	pages := []struct {
		path, perm, kind, title, sub string
		schedules, events            bool
		perms                        []string
	}{
		{"/monitor", "monitor.view", "monitor", "Monitor Ujian", "Pantau peserta secara langsung. Data diperbarui otomatis.", true, false, []string{"monitor.reset", "monitor.finish", "jadwal.pause"}},
		{"/ujian-peserta", "monitor.view", "ujian-peserta", "Ujian Peserta", "Daftar pengerjaan peserta per jadwal. Reset mengembalikan peserta ke belum mulai.", true, false, []string{"monitor.reset", "monitor.finish", "jadwal.pause"}},
		{"/login-peserta", "monitor.reset", "login-peserta", "Login Peserta", "", true, false, []string{"monitor.reset"}},
		{"/koreksi", "koreksi.view", "koreksi", "Koreksi Uraian", "Beri nilai jawaban uraian dan isian yang dinilai manual.", true, false, []string{"koreksi.save"}},
		{"/hasil", "hasil.view", "hasil", "Hasil Ujian", "", true, false, []string{"hasil.detail"}},
		{"/summary", "summary.view", "summary", "Summary Bank Soal", "Analisis butir: tingkat kesukaran, daya beda, dan pengecoh.", false, false, []string{"summary.generate"}},
		{"/ledger", "ledger.view", "ledger", "Ledger Nilai", "Rekap nilai peserta untuk semua jadwal dalam satu kegiatan.", false, true, nil},
		{"/setting", "setting.view", "setting", "Setting", "", false, false, []string{"setting.update", "setting.shortcut", "setting.device", "setting.backup"}},
	}
	for _, p := range pages {
		p := p
		admin.Get(p.path, a.adminPage(p.perm, p.kind, func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error {
			op := web.OpsPage{Kind: p.kind, Title: p.title, Subtitle: p.sub, CSRF: a.csrfOf(c), Perms: map[string]bool{}}
			for _, perm := range p.perms {
				op.Perms[perm] = can(perm)
			}
			ctx := c.UserContext()
			if p.schedules {
				list, err := a.events.ListSchedules(ctx, "")
				if err != nil {
					return err
				}
				for _, s := range list {
					label := s.Name
					if s.EventName != "" {
						label += " - " + s.EventName
					}
					if s.SessionName != "" {
						label += " (" + s.SessionName + ")"
					}
					op.Schedules = append(op.Schedules, web.SelectOption{Value: s.ID.String(), Label: label})
				}
			}
			if p.kind == "monitor" || p.kind == "ujian-peserta" || p.kind == "hasil" || p.kind == "ledger" {
				op.Majors = a.majorFilterOpts(c)
				op.Groups = a.groupFilterOpts(c)
				op.Rooms = a.roomFilterOpts(c, "")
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

// ttlText memformat masa berlaku token (detik) agar mudah dibaca.
func ttlText(sec int) string {
	if sec <= 0 {
		sec = 900
	}
	d := time.Duration(sec) * time.Second
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%d jam", int(d.Hours()))
	case d%time.Minute == 0:
		return fmt.Sprintf("%d menit", int(d.Minutes()))
	default:
		return fmt.Sprintf("%d detik", sec)
	}
}
