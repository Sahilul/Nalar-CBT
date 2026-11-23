package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
)

// PermRow adalah satu izin beserta role yang memilikinya.
type PermRow struct {
	ID          int32
	Code        string
	Module      string
	Action      string
	Description string
	RoleIDs     []int16
}

// PermissionService mengelola matriks role × izin.
type PermissionService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewPermissionService membuat PermissionService.
func NewPermissionService(pool *pgxpool.Pool) *PermissionService {
	return &PermissionService{q: gen.New(pool), pool: pool}
}

// Matrix mengembalikan semua izin dengan role yang memilikinya.
func (s *PermissionService) Matrix(ctx context.Context) ([]PermRow, error) {
	rows, err := s.q.ListPermissionsWithRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PermRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, PermRow{
			ID: r.ID, Code: r.Code, Module: r.Module, Action: r.Action,
			Description: r.Description, RoleIDs: r.RoleIds,
		})
	}
	return out, nil
}

// SaveRolePermissions mengganti seluruh izin sebuah role dalam satu transaksi.
func (s *PermissionService) SaveRolePermissions(ctx context.Context, roleID int16, permIDs []int32) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := s.q.WithTx(tx)
	if err := q.DeleteRolePermissions(ctx, roleID); err != nil {
		return err
	}
	for _, pid := range permIDs {
		if err := q.InsertRolePermission(ctx, gen.InsertRolePermissionParams{
			RoleID: roleID, PermissionID: pid,
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
