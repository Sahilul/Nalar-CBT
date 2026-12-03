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

// ErrAdminOnly menandakan role selain admin mencoba memberi role admin atau
// mengubah akun admin.
var ErrAdminOnly = errors.New("hanya admin yang boleh memberi role admin atau mengubah akun admin")

// ErrSelfAccount menandakan pengguna mencoba menghapus atau menonaktifkan
// akunnya sendiri.
var ErrSelfAccount = errors.New("akun yang sedang kamu pakai tidak bisa dihapus atau dinonaktifkan")

// ErrLastAdmin menandakan perubahan akan menghabiskan admin aktif.
var ErrLastAdmin = errors.New("harus tersisa minimal satu admin aktif")

// Actor adalah pengguna yang sedang melakukan perubahan.
type Actor struct {
	ID   uuid.UUID
	Role string
}

// GuardAdminRole menolak role selain admin yang mengubah akun admin
// (targetRole) atau memberi role admin (newRole).
func GuardAdminRole(actorRole, targetRole, newRole string) error {
	if actorRole == AdminRole {
		return nil
	}
	if targetRole == AdminRole || newRole == AdminRole {
		return ErrAdminOnly
	}
	return nil
}

// UserChange merangkum perubahan akun yang mengharuskan sesinya dicabut.
type UserChange struct {
	RoleChanged     bool
	Deactivated     bool
	PasswordChanged bool
}

// Revoke melaporkan apakah sesi pengguna perlu dicabut.
func (c UserChange) Revoke() bool { return c.RoleChanged || c.Deactivated || c.PasswordChanged }

// adminLock mengurutkan perubahan akun admin supaya dua permintaan bersamaan
// tidak sama-sama lolos cek "admin terakhir".
const adminLock = "SELECT pg_advisory_xact_lock(hashtext('nalar.users.admin'))"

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
// Role selain admin tidak boleh mengubah akun admin atau memberi role admin;
// akun sendiri tidak bisa dinonaktifkan; admin aktif terakhir tidak bisa
// dinonaktifkan atau diturunkan rolenya.
func (s *UserService) Update(ctx context.Context, actor Actor, id uuid.UUID, in UserInput) (UserChange, error) {
	var ch UserChange
	if err := validateUser(in, false); err != nil {
		return ch, err
	}
	var hash string
	if in.Password != "" {
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			return ch, err
		}
		hash = h
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ch, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, adminLock); err != nil {
		return ch, err
	}
	q := s.q.WithTx(tx)
	cur, err := q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ch, ErrUserNotFound
		}
		return ch, err
	}
	if err := GuardAdminRole(actor.Role, cur.RoleCode, in.RoleCode); err != nil {
		return ch, err
	}
	role, err := q.GetRoleByCode(ctx, in.RoleCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ch, fmt.Errorf("%w: role tidak dikenal", ErrValidation)
		}
		return ch, err
	}
	ch = UserChange{
		RoleChanged:     cur.RoleCode != role.Code,
		Deactivated:     cur.IsActive && !in.IsActive,
		PasswordChanged: hash != "",
	}
	if id == actor.ID && !in.IsActive {
		return ch, ErrSelfAccount
	}
	if cur.RoleCode == AdminRole && cur.IsActive && (ch.RoleChanged || ch.Deactivated) {
		n, err := q.CountActiveAdminsExcept(ctx, []uuid.UUID{id})
		if err != nil {
			return ch, err
		}
		if n == 0 {
			return ch, ErrLastAdmin
		}
	}
	err = q.UpdateUser(ctx, gen.UpdateUserParams{
		ID:       id,
		Username: strings.TrimSpace(in.Username),
		Email:    textOrNull(in.Email),
		Name:     strings.TrimSpace(in.Name),
		RoleID:   role.ID,
		IsActive: in.IsActive,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return ch, ErrUsernameTaken
		}
		return ch, err
	}
	if hash != "" {
		if err := q.UpdateUserPassword(ctx, gen.UpdateUserPasswordParams{ID: id, PasswordHash: hash}); err != nil {
			return ch, err
		}
	}
	return ch, tx.Commit(ctx)
}

// Delete menghapus pengguna terpilih. Akun sendiri dan admin aktif terakhir
// tidak bisa dihapus; role selain admin tidak bisa menghapus akun admin.
func (s *UserService) Delete(ctx context.Context, actor Actor, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	for _, id := range ids {
		if id == actor.ID {
			return 0, ErrSelfAccount
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, adminLock); err != nil {
		return 0, err
	}
	q := s.q.WithTx(tx)
	if actor.Role != AdminRole {
		// Akun admin yang nonaktif pun hanya boleh dihapus admin.
		var hasAdmin bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN roles r ON r.id = u.role_id
			WHERE r.code = 'admin' AND u.id = ANY($1::uuid[]))`, ids).Scan(&hasAdmin); err != nil {
			return 0, err
		}
		if hasAdmin {
			return 0, ErrAdminOnly
		}
	}
	admins, err := q.CountActiveAdminsIn(ctx, ids)
	if err != nil {
		return 0, err
	}
	if admins > 0 {
		left, err := q.CountActiveAdminsExcept(ctx, ids)
		if err != nil {
			return 0, err
		}
		if left == 0 {
			return 0, ErrLastAdmin
		}
	}
	if err := q.DeleteUsers(ctx, ids); err != nil {
		return 0, err
	}
	return int64(len(ids)), tx.Commit(ctx)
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

// SetupNeeded melaporkan apakah halaman setup awal perlu dibuka: belum ada
// akun pengguna dan tanda setup.done di settings belum pernah ditulis. Bila
// semua akun terhapus setelah setup, setup tidak terbuka lagi; pulihkan akun
// admin lewat ADMIN_RESET_PASSWORD.
func (s *UserService) SetupNeeded(ctx context.Context) (bool, error) {
	return s.q.SetupNeeded(ctx)
}

// CreateFirstAdmin membuat akun admin pertama dari halaman setup awal dan
// menulis tanda setup.done. Kunci advisory memastikan hanya satu permintaan
// yang berhasil bila dua orang mengirim form bersamaan; berikutnya mendapat
// ErrSetupDone.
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
	q := gen.New(tx)
	needed, err := q.SetupNeeded(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if !needed {
		return uuid.Nil, ErrSetupDone
	}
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
	if err := q.MarkSetupDone(ctx); err != nil {
		return uuid.Nil, err
	}
	return u.ID, tx.Commit(ctx)
}
