package server

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/service"
	"nalar/internal/web"
)

// Isi Beranda dibatasi supaya halamannya tetap sekali pandang; sisanya ada di
// menu masing-masing.
const (
	dashMaxRunning = 4
	dashMaxToday   = 4
	dashMaxBanks   = 4
)

// dashboardView menyusun ringkasan Beranda sesuai izin pengguna. Bagian yang
// gagal dimuat dilewati supaya Beranda tetap terbuka.
func (a *App) dashboardView(c *fiber.Ctx, can web.CanFunc) web.DashView {
	ctx := c.UserContext()
	v := web.DashView{Now: time.Now()}
	if can("koreksi.view") {
		v.ShowPending, v.Pending = true, a.pendingCorrections(c)
	}
	if can("token.view") && a.tokens != nil {
		if st, err := a.tokens.State(ctx); err != nil {
			a.log.Error("beranda: token", "err", err)
		} else {
			v.ShowToken = true
			if st.Active != nil {
				v.Token = st.Active.Value
				if st.NextAt != nil {
					v.TokenNote = "Berganti pukul " + clockText(*st.NextAt)
				}
			}
		}
	}
	running := map[uuid.UUID]bool{}
	if can("monitor.view") && a.monitors != nil {
		v.ShowRunning = true
		v.Running, v.MoreRunning = a.dashRunning(ctx, running)
	}
	if can("jadwal.view") && a.events != nil {
		v.ShowToday = true
		v.Today = a.dashToday(ctx, running)
	}
	if uid, ok := correctorScope(c); ok && uid != nil && can("bank.view") {
		v.ShowBanks = true
		v.Banks = a.dashBanks(ctx, *uid)
	}
	return v
}

func (a *App) dashRunning(ctx context.Context, seen map[uuid.UUID]bool) (out []web.DashRunning, more int) {
	list, err := a.monitors.RunningSchedules(ctx)
	if err != nil {
		a.log.Error("beranda: jadwal berlangsung", "err", err)
		return nil, 0
	}
	active := a.activeAttempts(ctx, list)
	slices.SortStableFunc(list, func(x, y service.MonitorSchedule) int { return cmp.Compare(active[y.ID], active[x.ID]) })
	blurLimit := a.settings.GetInt(ctx, "security.max_blur")
	for _, s := range list {
		seen[s.ID] = true
		if len(out) == dashMaxRunning {
			more++
			continue
		}
		snap, err := a.monitors.Snapshot(ctx, s.ID)
		if err != nil {
			a.log.Error("beranda: monitor", "err", err)
			continue
		}
		r := web.DashRunning{ID: s.ID.String(), Name: s.Name, EventName: s.EventName, SessionName: s.SessionName}
		for _, row := range snap.Rows {
			switch {
			case needsAttention(row, blurLimit, snap.At):
				r.Attn++
			case row.Status == "not_started":
				// Sama dengan saringan bawaan Monitor: peserta sesi lain belum dihitung.
				if s.SessionName == "" || row.SessionName == s.SessionName {
					r.Idle++
				}
			case row.Status == "submitted" || row.Status == "graded":
				r.Done++
			default:
				r.Run++
			}
		}
		out = append(out, r)
	}
	return out, more
}

// activeAttempts menghitung peserta yang sedang mengerjakan per jadwal, supaya
// jadwal yang paling ramai tampil lebih dulu.
func (a *App) activeAttempts(ctx context.Context, list []service.MonitorSchedule) map[uuid.UUID]int {
	ids := make([]uuid.UUID, len(list))
	for i, s := range list {
		ids[i] = s.ID
	}
	out := map[uuid.UUID]int{}
	rows, err := a.pool.Query(ctx, `
		SELECT schedule_id, count(*)::int FROM exam_attempts
		WHERE schedule_id = ANY($1) AND status IN ('in_progress', 'paused', 'transition', 'blocked')
		GROUP BY schedule_id`, ids)
	if err != nil {
		a.log.Error("beranda: hitung peserta", "err", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			a.log.Error("beranda: hitung peserta", "err", err)
			return out
		}
		out[id] = n
	}
	return out
}

// needsAttention sama dengan tab "Perlu perhatian" di Monitor (pages.js).
func needsAttention(r service.MonitorRow, blurLimit int, now time.Time) bool {
	done := r.Status == "submitted" || r.Status == "graded"
	if (r.Blocked && !done) || r.Status == "blocked" || r.RetakeState == "can_retake" {
		return true
	}
	if done || r.Status == "not_started" {
		return false
	}
	if blurLimit > 0 && int(r.BlurCount) >= blurLimit {
		return true
	}
	return r.DeadlineAt != nil && r.DeadlineAt.Sub(now) < 5*time.Minute
}

func (a *App) dashToday(ctx context.Context, running map[uuid.UUID]bool) []web.DashToday {
	list, err := a.events.ListSchedules(ctx, "")
	if err != nil {
		a.log.Error("beranda: jadwal hari ini", "err", err)
		return nil
	}
	today := service.Today().Time
	var out []web.DashToday
	for _, s := range list {
		if s.ExamDate == nil || !sameDate(*s.ExamDate, today) || running[s.ID] || len(out) == dashMaxToday {
			continue
		}
		note := s.EventName
		if !s.IsActive {
			note = "Jadwal nonaktif"
		} else if s.PartCount == 0 {
			note = "Bank soal belum dipilih"
		}
		out = append(out, web.DashToday{Time: s.StartTime, Name: s.Name, Note: note})
	}
	return out
}

func sameDate(a, b time.Time) bool {
	return a.Format(time.DateOnly) == b.Format(time.DateOnly)
}

func (a *App) dashBanks(ctx context.Context, author uuid.UUID) []web.DashBank {
	rows, err := a.pool.Query(ctx, `
		SELECT b.id, b.code, b.name, b.is_locked,
		       (SELECT count(*) FROM questions q WHERE q.bank_id = b.id)::int,
		       (SELECT COALESCE(sum(l.max_questions), 0) FROM question_bank_blueprint_limits l WHERE l.bank_id = b.id)::int
		FROM question_banks b WHERE b.author_id = $1
		ORDER BY b.updated_at DESC LIMIT $2`, author, dashMaxBanks)
	if err != nil {
		a.log.Error("beranda: bank soal", "err", err)
		return nil
	}
	defer rows.Close()
	var out []web.DashBank
	for rows.Next() {
		var id uuid.UUID
		var b web.DashBank
		if err := rows.Scan(&id, &b.Code, &b.Name, &b.Locked, &b.Filled, &b.Total); err != nil {
			a.log.Error("beranda: bank soal", "err", err)
			return out
		}
		b.ID = id.String()
		out = append(out, b)
	}
	return out
}
