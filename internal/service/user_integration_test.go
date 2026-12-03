package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/db"
	"nalar/internal/testutil"
)

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testutil.NewPool(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	return pool
}

func mustCreateUser(t *testing.T, svc *UserService, username, role string) uuid.UUID {
	t.Helper()
	id, err := svc.Create(context.Background(), UserInput{Username: username, Name: username, Password: "rahasia-uji-1", RoleCode: role, IsActive: true})
	if err != nil {
		t.Fatalf("buat %s: %v", username, err)
	}
	return id
}

// L7: tanda setup.done membuat halaman setup tidak terbuka lagi walau semua
// akun terhapus.
func TestSetupNeededPersisted(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	svc := NewUserService(pool)

	if need, err := svc.SetupNeeded(ctx); err != nil || !need {
		t.Fatalf("database baru: SetupNeeded = %v, %v; mau true", need, err)
	}
	if _, err := svc.CreateFirstAdmin(ctx, UserInput{Username: "kepala", Name: "Kepala", Password: "rahasia-uji-1"}); err != nil {
		t.Fatalf("CreateFirstAdmin: %v", err)
	}
	testutil.MustExec(t, pool, "DELETE FROM users")
	if need, err := svc.SetupNeeded(ctx); err != nil || need {
		t.Fatalf("setelah setup dan semua akun terhapus: SetupNeeded = %v, %v; mau false", need, err)
	}
	if _, err := svc.CreateFirstAdmin(ctx, UserInput{Username: "penyusup", Name: "X", Password: "rahasia-uji-1"}); !errors.Is(err, ErrSetupDone) {
		t.Fatalf("setup kedua harus ErrSetupDone, dapat %v", err)
	}
}

// L6 dan L7: aturan akun admin di Update dan Delete.
func TestUserAdminGuards(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	svc := NewUserService(pool)

	adminA := mustCreateUser(t, svc, "admin_a", AdminRole)
	op := mustCreateUser(t, svc, "operator_1", "operator")
	opActor := Actor{ID: op, Role: "operator"}
	aActor := Actor{ID: adminA, Role: AdminRole}

	in := func(name, role string, active bool) UserInput {
		return UserInput{Username: name, Name: name, RoleCode: role, IsActive: active}
	}

	// Operator tidak bisa menjadikan dirinya admin, mengubah akun admin, atau
	// menghapus akun admin.
	if _, err := svc.Update(ctx, opActor, op, in("operator_1", AdminRole, true)); !errors.Is(err, ErrAdminOnly) {
		t.Errorf("operator jadi admin: mau ErrAdminOnly, dapat %v", err)
	}
	if _, err := svc.Update(ctx, opActor, adminA, UserInput{Username: "admin_a", Name: "x", RoleCode: AdminRole, IsActive: true, Password: "password-baru-1"}); !errors.Is(err, ErrAdminOnly) {
		t.Errorf("operator reset password admin: mau ErrAdminOnly, dapat %v", err)
	}
	if _, err := svc.Delete(ctx, opActor, []uuid.UUID{adminA}); !errors.Is(err, ErrAdminOnly) {
		t.Errorf("operator hapus admin: mau ErrAdminOnly, dapat %v", err)
	}

	// Akun sendiri tidak bisa dihapus atau dinonaktifkan.
	if _, err := svc.Delete(ctx, aActor, []uuid.UUID{adminA, op}); !errors.Is(err, ErrSelfAccount) {
		t.Errorf("hapus diri sendiri: mau ErrSelfAccount, dapat %v", err)
	}
	if _, err := svc.Update(ctx, aActor, adminA, in("admin_a", AdminRole, false)); !errors.Is(err, ErrSelfAccount) {
		t.Errorf("nonaktifkan diri sendiri: mau ErrSelfAccount, dapat %v", err)
	}

	// Admin aktif terakhir tidak bisa dihapus, dinonaktifkan, atau diturunkan.
	other := Actor{ID: uuid.New(), Role: AdminRole}
	if _, err := svc.Delete(ctx, other, []uuid.UUID{adminA}); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("hapus admin terakhir: mau ErrLastAdmin, dapat %v", err)
	}
	if _, err := svc.Update(ctx, other, adminA, in("admin_a", "guru", true)); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("turunkan admin terakhir: mau ErrLastAdmin, dapat %v", err)
	}

	// Dengan admin kedua, admin A boleh diturunkan; perubahan role dilaporkan
	// supaya sesinya dicabut.
	adminB := mustCreateUser(t, svc, "admin_b", AdminRole)
	ch, err := svc.Update(ctx, Actor{ID: adminB, Role: AdminRole}, adminA, in("admin_a", "guru", true))
	if err != nil {
		t.Fatalf("turunkan admin A: %v", err)
	}
	if !ch.RoleChanged || !ch.Revoke() {
		t.Errorf("perubahan role harus mencabut sesi: %+v", ch)
	}
	ch, err = svc.Update(ctx, aActor, op, UserInput{Username: "operator_1", Name: "Op", RoleCode: "operator", IsActive: true, Password: "password-baru-1"})
	if err != nil {
		t.Fatalf("ganti password operator: %v", err)
	}
	if !ch.PasswordChanged || ch.RoleChanged || !ch.Revoke() {
		t.Errorf("ganti password harus mencabut sesi: %+v", ch)
	}
	ch, err = svc.Update(ctx, aActor, op, in("operator_1", "operator", true))
	if err != nil || ch.Revoke() {
		t.Errorf("ubah tanpa perubahan akses tidak perlu cabut sesi: %+v, %v", ch, err)
	}
}

// L6: role admin selalu memegang semua izin walau isi role_permissions-nya
// terhapus.
func TestAdminAlwaysHasAllPermissions(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	testutil.MustExec(t, pool, "DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE code = 'admin')")
	svc := NewAuthService(pool, nil, nil, nil)
	perms, err := svc.Permissions(ctx, AdminRole)
	if err != nil {
		t.Fatalf("Permissions: %v", err)
	}
	var total int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM permissions").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total == 0 || len(perms) != total || !perms["setting.menu"] {
		t.Fatalf("admin punya %d dari %d izin (setting.menu=%v)", len(perms), total, perms["setting.menu"])
	}
}

// L1: sesi akun yang dinonaktifkan, dihapus, atau berganti role ditolak.
func TestCheckSessionRejectsChangedAccount(t *testing.T) {
	pool := migratedPool(t)
	rdb := testutil.NewRedis(t)
	ctx := context.Background()
	users := NewUserService(pool)
	svc := NewAuthService(pool, auth.NewSessionStore(rdb, time.Hour), nil, nil)

	id := mustCreateUser(t, users, "guru_1", "guru")
	sess := auth.Session{UserID: id.String(), RoleCode: "guru"}
	if ok, err := svc.CheckSession(ctx, sess); err != nil || !ok {
		t.Fatalf("akun aktif: CheckSession = %v, %v", ok, err)
	}
	if ok, _ := svc.CheckSession(ctx, auth.Session{UserID: id.String(), RoleCode: AdminRole}); ok {
		t.Error("sesi dengan role lama (admin) harus ditolak")
	}
	testutil.MustExec(t, pool, "UPDATE users SET is_active = false WHERE id = $1", id)
	// RevokeUser juga membuang cache cek akun.
	if err := svc.RevokeUser(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	if ok, _ := svc.CheckSession(ctx, sess); ok {
		t.Error("akun nonaktif harus ditolak")
	}
	if ok, _ := svc.CheckSession(ctx, auth.Session{UserID: uuid.NewString(), RoleCode: "guru"}); ok {
		t.Error("akun yang tidak ada harus ditolak")
	}
}

// L2: key limiter tidak membedakan huruf besar/kecil username, salah password
// dari satu IP tidak mengunci akun untuk IP lain, dan ada batas per IP.
func TestLoginLimiter(t *testing.T) {
	pool := migratedPool(t)
	rdb := testutil.NewRedis(t)
	ctx := context.Background()
	mustCreateUser(t, NewUserService(pool), "budi", "guru")

	acct := auth.NewLoginLimiter(rdb, 3, time.Minute)
	ip := auth.NewLoginLimiter(rdb, 5, time.Minute).WithPrefix("nalar:login-ip-test:")
	svc := NewAuthService(pool, auth.NewSessionStore(rdb, time.Hour), acct, ip)

	for _, u := range []string{"budi", "BUDI", "Budi"} {
		if _, _, err := svc.Login(ctx, u, "salah-salah", "10.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("login salah %s: %v", u, err)
		}
	}
	if _, _, err := svc.Login(ctx, "bUdI", "rahasia-uji-1", "10.0.0.1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("variasi huruf besar/kecil harus memakai hitungan yang sama, dapat %v", err)
	}
	if _, _, err := svc.Login(ctx, "budi", "rahasia-uji-1", "10.0.0.2"); err != nil {
		t.Fatalf("IP lain tidak boleh ikut terkunci: %v", err)
	}

	// Batas per IP berlaku lintas username.
	for _, u := range []string{"x1", "x2", "x3", "x4", "x5"} {
		_, _, _ = svc.Login(ctx, u, "salah", "10.0.0.9")
	}
	if _, _, err := svc.Login(ctx, "budi", "rahasia-uji-1", "10.0.0.9"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("IP yang menebak banyak username harus dibatasi, dapat %v", err)
	}
}

func TestLoginLimitKeys(t *testing.T) {
	a, ipA := LoginLimitKeys(" Admin ", "1.2.3.4")
	b, _ := LoginLimitKeys("aDMIN", "1.2.3.4")
	if a != b || a != "admin|1.2.3.4" || ipA != "1.2.3.4" {
		t.Fatalf("key = %q %q %q", a, b, ipA)
	}
}

func TestGuardAdminRole(t *testing.T) {
	cases := []struct {
		actor, target, newRole string
		ok                     bool
	}{
		{AdminRole, AdminRole, AdminRole, true},
		{AdminRole, "guru", AdminRole, true},
		{"operator", "guru", "operator", true},
		{"operator", "", "guru", true},
		{"operator", "", AdminRole, false},
		{"operator", AdminRole, "", false},
		{"operator", "guru", AdminRole, false},
	}
	for _, c := range cases {
		err := GuardAdminRole(c.actor, c.target, c.newRole)
		if (err == nil) != c.ok {
			t.Errorf("GuardAdminRole(%q,%q,%q) = %v, mau ok=%v", c.actor, c.target, c.newRole, err, c.ok)
		}
	}
}

func TestValidShortcutHref(t *testing.T) {
	for href, want := range map[string]bool{
		"/dapur/jadwal":          true,
		"/dapur/hasil?event=1":   true,
		"javascript:alert(1)":    false,
		"https://contoh.id":      false,
		"//contoh.id/x":          false,
		"/\\contoh.id":           false,
		"dapur/jadwal":           false,
		" /dapur":                false,
		"/dapur\njavascript:x()": false,
	} {
		if got := ValidShortcutHref(href); got != want {
			t.Errorf("ValidShortcutHref(%q) = %v, mau %v", href, got, want)
		}
	}
}
