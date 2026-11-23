package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/service"
	"nalar/internal/web"
)

// Helper opsi dropdown filter daftar. Galat diabaikan: filter tetap tampil kosong.

func (a *App) majorFilterOpts(c *fiber.Ctx) []web.SelectOption {
	rows, _, _ := a.master.Majors(c.UserContext(), "", 1, 500)
	out := make([]web.SelectOption, 0, len(rows))
	for _, m := range rows {
		out = append(out, web.SelectOption{Value: m.ID.String(), Label: m.Name})
	}
	return out
}

func (a *App) groupFilterOpts(c *fiber.Ctx) []web.SelectOption {
	rows, _ := a.master.Groups(c.UserContext())
	out := make([]web.SelectOption, 0, len(rows))
	for _, g := range rows {
		out = append(out, web.SelectOption{Value: g.ID.String(), Label: g.Name})
	}
	return out
}

func (a *App) subjectFilterOpts(c *fiber.Ctx) []web.SelectOption {
	rows, _, _ := a.master.Subjects(c.UserContext(), "", 1, 500)
	out := make([]web.SelectOption, 0, len(rows))
	for _, s := range rows {
		out = append(out, web.SelectOption{Value: s.ID.String(), Label: s.Name})
	}
	return out
}

func (a *App) eventFilterOpts(c *fiber.Ctx) []web.SelectOption {
	rows, _ := a.events.ListEvents(c.UserContext(), "")
	out := make([]web.SelectOption, 0, len(rows))
	for _, e := range rows {
		out = append(out, web.SelectOption{Value: e.ID.String(), Label: e.Name})
	}
	return out
}

// roomFilterOpts mengembalikan ruang semua event (label "Event / Ruang") atau satu event.
func (a *App) roomFilterOpts(c *fiber.Ctx, eventID string) []web.SelectOption {
	events, _ := a.events.ListEvents(c.UserContext(), "")
	out := []web.SelectOption{}
	for _, e := range events {
		if eventID != "" && e.ID.String() != eventID {
			continue
		}
		rooms, _ := a.events.ListRooms(c.UserContext(), e.ID)
		for _, r := range rooms {
			out = append(out, web.SelectOption{Value: r.ID.String(), Label: e.Name + " / " + r.Name})
		}
	}
	return out
}

func (a *App) sessionFilterOpts(c *fiber.Ctx, eventID string) []web.SelectOption {
	events, _ := a.events.ListEvents(c.UserContext(), "")
	out := []web.SelectOption{}
	for _, e := range events {
		if eventID != "" && e.ID.String() != eventID {
			continue
		}
		ss, _ := a.events.ListSessions(c.UserContext(), e.ID)
		for _, s := range ss {
			out = append(out, web.SelectOption{Value: s.ID.String(), Label: e.Name + " / " + s.Name})
		}
	}
	return out
}

func (a *App) authorFilterOpts(c *fiber.Ctx) []web.SelectOption {
	rows, _, _ := a.users.List(c.UserContext(), "", "", 1, 500)
	out := make([]web.SelectOption, 0, len(rows))
	for _, u := range rows {
		out = append(out, web.SelectOption{Value: u.ID.String(), Label: u.Name})
	}
	return out
}

// uuidQuery mengembalikan nilai query bila UUID valid, selain itu "".
func uuidQuery(c *fiber.Ctx, key string) string {
	v := c.Query(key)
	if _, err := uuid.Parse(v); err != nil {
		return ""
	}
	return v
}

func studentFilterFromQuery(c *fiber.Ctx) service.StudentFilter {
	return service.StudentFilter{
		Q:         c.Query("q"),
		MajorID:   uuidQuery(c, "major_id"),
		GroupID:   uuidQuery(c, "group_id"),
		RoomID:    uuidQuery(c, "room_id"),
		EventID:   uuidQuery(c, "event_id"),
		SessionID: uuidQuery(c, "session_id"),
	}
}

// studentSetFromQuery mengembalikan himpunan peserta sesuai filter query, atau nil bila tanpa filter.
// ignoreEvent dipakai saat event_id adalah parameter utama halaman (ledger), bukan filter.
func (a *App) studentSetFromQuery(c *fiber.Ctx, ignoreEvent bool) (map[uuid.UUID]bool, error) {
	f := studentFilterFromQuery(c)
	if ignoreEvent {
		f.EventID = ""
	}
	if f.IsEmpty() {
		return nil, nil
	}
	return a.students.IDSet(c.UserContext(), f)
}
