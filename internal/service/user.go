package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/db/gen"
)

// ErrUserNotFound menandakan pengguna tidak ada.
var ErrUserNotFound = errors.New("pengguna tidak ditemukan")

// ErrUsernameTaken menandakan username/email sudah dipakai.
var ErrUsernameTaken = errors.New("username atau email sudah dipakai")

// ErrValidation menandakan input tidak valid.
var ErrValidation = errors.New("input tidak valid")

// UserInput adalah data form pengguna.
type UserInput struct {
	Username string
	Email    string
	Name     string
	Password string
	RoleCode string
	IsActive bool
}

// UserView adalah baris pengguna untuk ditampilkan.
type UserView struct {
	ID          uuid.UUID
	Username    string
	Email       string
	Name        string
	RoleCode    string
	RoleName    string
	IsActive    bool
	LastLoginAt string
}

// UserService mengelola CRUD pengguna.
type UserService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// NewUserService membuat UserService.
func NewUserService(pool *pgxpool.Pool) *UserService {
	return &UserService{q: gen.New(pool), pool: pool}
}

// List mengembalikan pengguna dengan filter dan paginasi.
func (s *UserService) List(ctx context.Context, q, roleCode string, page, perPage int) ([]UserView, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 5000 { // 5000 = pilihan "Semua" (web.PerPageAll)
		perPage = 25
	}
	params := gen.ListUsersParams{
		Q:        textOrNull(q),
		RoleCode: textOrNull(roleCode),
		Off:      int32((page - 1) * perPage), //nolint:gosec // page dibatasi
		Lim:      int32(perPage),              //nolint:gosec // perPage dibatasi
	}
	rows, err := s.q.ListUsers(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountUsers(ctx, gen.CountUsersParams{Q: params.Q, RoleCode: params.RoleCode})
	if err != nil {
		return nil, 0, err
	}
	out := make([]UserView, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserView{
			ID:          r.ID,
			Username:    r.Username,
			Email:       r.Email.String,
			Name:        r.Name,
			RoleCode:    r.RoleCode,
			RoleName:    r.RoleName,
			IsActive:    r.IsActive,
			LastLoginAt: formatTS(r.LastLoginAt),
		})
	}
	return out, total, nil
}

// Create membuat pengguna baru.
func (s *UserService) Create(ctx context.Context, in UserInput) (uuid.UUID, error) {
	if err := validateUser(in, true); err != nil {
		return uuid.Nil, err
	}
	role, err := s.q.GetRoleByCode(ctx, in.RoleCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("%w: role tidak dikenal", ErrValidation)
		}
		return uuid.Nil, err
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return uuid.Nil, err
	}
	u, err := s.q.CreateUser(ctx, gen.CreateUserParams{
		Username:     strings.TrimSpace(in.Username),
		Email:        textOrNull(in.Email),
		Name:         strings.TrimSpace(in.Name),
		PasswordHash: hash,
		RoleID:       role.ID,
		IsActive:     in.IsActive,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return uuid.Nil, ErrUsernameTaken
		}
		return uuid.Nil, err
	}
	return u.ID, nil
}

// Update mengubah data pengguna. Password kosong berarti tidak diubah.
func (s *UserService) Update(ctx context.Context, id uuid.UUID, in UserInput) error {
	if err := validateUser(in, false); err != nil {
		return err
	}
	role, err := s.q.GetRoleByCode(ctx, in.RoleCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: role tidak dikenal", ErrValidation)
		}
		return err
	}
	err = s.q.UpdateUser(ctx, gen.UpdateUserParams{
		ID:       id,
		Username: strings.TrimSpace(in.Username),
		Email:    textOrNull(in.Email),
		Name:     strings.TrimSpace(in.Name),
		RoleID:   role.ID,
		IsActive: in.IsActive,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrUsernameTaken
		}
		return err
	}
	if in.Password != "" {
		hash, herr := auth.HashPassword(in.Password)
		if herr != nil {
			return herr
		}
		if herr = s.q.UpdateUserPassword(ctx, gen.UpdateUserPasswordParams{ID: id, PasswordHash: hash}); herr != nil {
			return herr
		}
	}
	return nil
}

// Delete menghapus pengguna terpilih.
func (s *UserService) Delete(ctx context.Context, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if err := s.q.DeleteUsers(ctx, ids); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

// Get mengambil satu pengguna.
func (s *UserService) Get(ctx context.Context, id uuid.UUID) (UserView, error) {
	r, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserView{}, ErrUserNotFound
		}
		return UserView{}, err
	}
	return UserView{
		ID:          r.ID,
		Username:    r.Username,
		Email:       r.Email.String,
		Name:        r.Name,
		RoleCode:    r.RoleCode,
		RoleName:    r.RoleName,
		IsActive:    r.IsActive,
		LastLoginAt: formatTS(r.LastLoginAt),
	}, nil
}

// Roles mengembalikan daftar role.
func (s *UserService) Roles(ctx context.Context) ([]gen.Role, error) {
	return s.q.ListRoles(ctx)
}

// ProfileInput adalah data form profil milik sendiri.
type ProfileInput struct {
	Name            string
	Email           string
	CurrentPassword string
	NewPassword     string
}

// ErrWrongPassword menandakan password lama tidak cocok.
var ErrWrongPassword = errors.New("password lama salah")

// UpdateProfile mengubah nama/email dan (opsional) password milik sendiri.
// Role dan status aktif tidak dapat diubah lewat jalur ini.
func (s *UserService) UpdateProfile(ctx context.Context, id uuid.UUID, in ProfileInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama wajib", ErrValidation)
	}
	cur, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		return err
	}
	if in.NewPassword != "" {
		if len(in.NewPassword) < 8 {
			return fmt.Errorf("%w: password baru minimal 8 karakter", ErrValidation)
		}
		ok, verr := auth.VerifyPassword(in.CurrentPassword, cur.PasswordHash)
		if verr != nil || !ok {
			return ErrWrongPassword
		}
	}
	err = s.q.UpdateUser(ctx, gen.UpdateUserParams{
		ID:       id,
		Username: cur.Username,
		Email:    textOrNull(in.Email),
		Name:     strings.TrimSpace(in.Name),
		RoleID:   cur.RoleID,
		IsActive: cur.IsActive,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return ErrUsernameTaken
		}
		return err
	}
	if in.NewPassword != "" {
		hash, herr := auth.HashPassword(in.NewPassword)
		if herr != nil {
			return herr
		}
		if herr = s.q.UpdateUserPassword(ctx, gen.UpdateUserPasswordParams{ID: id, PasswordHash: hash}); herr != nil {
			return herr
		}
	}
	return nil
}

func validateUser(in UserInput, requirePassword bool) error {
	if strings.TrimSpace(in.Username) == "" {
		return fmt.Errorf("%w: username wajib", ErrValidation)
	}
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("%w: nama wajib", ErrValidation)
	}
	if strings.TrimSpace(in.RoleCode) == "" {
		return fmt.Errorf("%w: role wajib", ErrValidation)
	}
	if requirePassword || in.Password != "" {
		if len(in.Password) < 8 {
			return fmt.Errorf("%w: password minimal 8 karakter", ErrValidation)
		}
	}
	return nil
}

func textOrNull(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func formatTS(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return "-"
	}
	return ts.Time.Format("2006-01-02 15:04")
}

func IsUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return pgErr.SQLState() == "23505"
	}
	return false
}

// ErrSetupDone dikembalikan CreateFirstAdmin bila sudah ada pengguna.
var ErrSetupDone = errors.New("setup awal sudah selesai")

// HasUsers melaporkan apakah sudah ada akun pengguna (admin/guru/operator).
// Selama belum ada, aplikasi menampilkan halaman setup awal.
func (s *UserService) HasUsers(ctx context.Context) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&exists)
	return exists, err
}

// CreateFirstAdmin membuat akun admin pertama dari halaman setup awal. Kunci
// advisory memastikan hanya satu permintaan yang berhasil bila dua orang
// mengirim form bersamaan; berikutnya mendapat ErrSetupDone.
func (s *UserService) CreateFirstAdmin(ctx context.Context, in UserInput) (uuid.UUID, error) {
	in.RoleCode, in.IsActive = "admin", true
	if err := validateUser(in, true); err != nil {
		return uuid.Nil, err
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return uuid.Nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('nalar.setup'))"); err != nil {
		return uuid.Nil, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&exists); err != nil {
		return uuid.Nil, err
	}
	if exists {
		return uuid.Nil, ErrSetupDone
	}
	q := gen.New(tx)
	role, err := q.GetRoleByCode(ctx, in.RoleCode)
	if err != nil {
		return uuid.Nil, fmt.Errorf("cari role admin: %w", err)
	}
	u, err := q.CreateUser(ctx, gen.CreateUserParams{
		Username:     strings.TrimSpace(in.Username),
		Email:        textOrNull(in.Email),
		Name:         strings.TrimSpace(in.Name),
		PasswordHash: hash,
		RoleID:       role.ID,
		IsActive:     true,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return u.ID, tx.Commit(ctx)
}
