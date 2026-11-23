package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// registerLedgerRoutes mendaftarkan rute ledger peserta.
func (a *App) registerLedgerRoutes(admin fiber.Router) {
	admin.Get("/ledger/event", a.requirePerm("ledger.view"), a.handleLedgerEvent)
}

// handleLedgerEvent menampilkan rekap nilai peserta per event.
func (a *App) handleLedgerEvent(c *fiber.Ctx) error {
	eid, err := uuid.Parse(c.Query("event_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Event tidak valid")
	}
	ledger, err := a.ledgers.ByEvent(c.UserContext(), eid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat ledger")
	}
	f := studentFilterFromQuery(c)
	f.EventID = ""
	if !f.IsEmpty() {
		set, ferr := a.students.IDSet(c.UserContext(), f)
		if ferr != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
		}
		kept := ledger.Rows[:0]
		for _, r := range ledger.Rows {
			if set[r.StudentID] {
				kept = append(kept, r)
			}
		}
		ledger.Rows = kept
	}
	return apiOK(c, fiber.Map{"ledger": ledger})
}
