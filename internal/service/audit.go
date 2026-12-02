package service

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
)

// AuditEntry adalah satu baris log audit untuk ditampilkan.
type AuditEntry struct {
	ID        int64
	Username  string
	Action    string
	Entity    string
	EntityID  string
	IP        string
	UserAgent string
	CreatedAt string
}

// AuditService membaca log audit.
type AuditService struct {
	q *gen.Queries
}

// NewAuditService membuat AuditService.
func NewAuditService(pool *pgxpool.Pool) *AuditService {
	return &AuditService{q: gen.New(pool)}
}

// List mengembalikan log audit terbaru dengan filter dan paginasi.
func (s *AuditService) List(ctx context.Context, q string, page, perPage int) ([]AuditEntry, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 5000 { // 5000 = pilihan "Semua" (web.PerPageAll)
		perPage = 50
	}
	params := gen.ListAuditLogsParams{
		Limit:  int32(perPage),              //nolint:gosec // perPage dibatasi
		Offset: int32((page - 1) * perPage), //nolint:gosec // page dibatasi
		Q:      textOrNull(q),
	}
	rows, err := s.q.ListAuditLogs(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountAuditLogs(ctx, params.Q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]AuditEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, AuditEntry{
			ID:        r.ID,
			Username:  r.Username,
			Action:    r.Action,
			Entity:    r.Entity,
			EntityID:  r.EntityID,
			IP:        r.Ip,
			UserAgent: r.UserAgent,
			CreatedAt: r.CreatedAt.Format(time.DateTime),
		})
	}
	return out, total, nil
}
