package server

import (
	"context"
	"encoding/json"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
	"nalar/internal/http/authmw"
)

// audit mencatat aksi ke tabel audit_logs. Kegagalan dicatat ke log, tidak
// menggagalkan request.
func (a *App) audit(c *fiber.Ctx, action, entityID string, detail map[string]any) {
	sess, _ := authmw.SessionFrom(c)
	a.auditAs(c, sess.UserID, sess.Username, action, "users", entityID, detail)
}

// auditAs mencatat aksi dengan identitas eksplisit (dipakai saat login, ketika
// sesi belum terpasang di context).
func (a *App) auditAs(c *fiber.Ctx, userID, username, action, entity, entityID string, detail map[string]any) {
	var uid pgtype.UUID
	if id, err := uuid.Parse(userID); err == nil {
		uid = pgtype.UUID{Bytes: id, Valid: true}
	}

	var detailJSON []byte
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			detailJSON = b
		}
	}
	if detailJSON == nil {
		detailJSON = []byte("{}")
	}

	err := gen.New(a.pool).InsertAuditLog(context.WithoutCancel(c.UserContext()), gen.InsertAuditLogParams{
		UserID:    uid,
		Username:  username,
		Action:    action,
		Entity:    entity,
		EntityID:  entityID,
		Detail:    detailJSON,
		Ip:        c.IP(),
		UserAgent: c.Get(fiber.HeaderUserAgent),
	})
	if err != nil {
		a.log.Error("tulis audit log gagal", "err", err, "action", action)
	}
}
