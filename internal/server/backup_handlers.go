package server

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
)

// registerBackupRoutes mendaftarkan rute backup/restore bank soal.
func (a *App) registerBackupRoutes(admin fiber.Router) {
	admin.Get("/backup/bank", a.requirePerm("bank.backup"), a.handleBankBackupExport)
	admin.Post("/backup/bank/restore", a.requirePerm("bank.backup"), a.handleBankBackupRestore)
}

// handleBankBackupExport mengunduh arsip zip satu bank soal.
func (a *App) handleBankBackupExport(c *fiber.Ctx) error {
	bid, err := uuid.Parse(c.Query("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	if _, err := a.bankByID(c, bid, service.BankRead); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", bankErrMsg(err))
		}
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", bankErrMsg(err))
	}
	data, filename, err := a.backups.ExportBank(c.UserContext(), bid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat backup")
	}
	a.audit(c, "backup.bank.export", bid.String(), nil)
	c.Set(fiber.HeaderContentType, "application/zip")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	return c.Send(data)
}

// handleBankBackupRestore memulihkan bank soal dari arsip zip.
func (a *App) handleBankBackupRestore(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	authorID, err := uuid.Parse(sess.UserID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas backup wajib diunggah")
	}
	f, err := fh.Open()
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	defer f.Close()
	// io.ReadFull: Read sekali bisa berhenti sebelum berkas besar habis.
	data := make([]byte, fh.Size)
	if _, err := io.ReadFull(f, data); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	bankID, err := a.backups.ImportBank(c.UserContext(), data, authorID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Restore gagal: "+err.Error())
	}
	a.audit(c, "backup.bank.restore", bankID.String(), nil)
	return apiOK(c, fiber.Map{"bank_id": bankID})
}

// registerSystemBackupRoutes mendaftarkan rute backup/restore sistem.
func (a *App) registerSystemBackupRoutes(admin fiber.Router) {
	admin.Get("/backup/system", a.requirePerm("setting.backup"), a.handleSystemBackupExport)
	admin.Post("/backup/system/restore", a.requirePerm("setting.backup"), a.handleSystemBackupRestore)
}

// handleSystemBackupExport mengunduh arsip backup seluruh sistem.
func (a *App) handleSystemBackupExport(c *fiber.Ctx) error {
	data, filename, err := a.sysbackups.Export(c.UserContext())
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat backup sistem")
	}
	a.audit(c, "backup.system.export", "", nil)
	c.Set(fiber.HeaderContentType, "application/zip")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	return c.Send(data)
}

// handleSystemBackupRestore memulihkan seluruh sistem dari arsip zip.
func (a *App) handleSystemBackupRestore(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas backup wajib diunggah")
	}
	f, err := fh.Open()
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	defer f.Close()
	// io.ReadFull: Read sekali bisa berhenti sebelum berkas besar habis.
	data := make([]byte, fh.Size)
	if _, err := io.ReadFull(f, data); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	if err := a.sysbackups.Import(c.UserContext(), data); err != nil {
		if errors.Is(err, service.ErrSystemBackupVersion) {
			return apiErr(c, fiber.StatusConflict, "VERSION", "Restore ditolak: "+strings.TrimPrefix(err.Error(), service.ErrSystemBackupVersion.Error()+": "))
		}
		a.log.Error("restore backup sistem gagal", "err", err)
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Restore gagal: "+err.Error())
	}
	a.audit(c, "backup.system.restore", "", nil)
	return apiOK(c, fiber.Map{"restored": true})
}
