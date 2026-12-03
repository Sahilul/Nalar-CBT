// Command tool adalah CLI untuk operasi Nalar CBT: migrate, seed, import-legacy, backup.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/config"
	"nalar/internal/db"
	"nalar/internal/db/gen"
	"nalar/internal/legacy"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `nalar tool: utilitas pemeliharaan

Pemakaian:
  tool migrate                     Jalankan migrasi database
  tool create-admin [flags]        Buat akun admin
  tool import-legacy -file <path>  Impor data master dari dump referensi
  tool healthcheck                 Cek endpoint /healthz server lokal
  tool fix-question-html [-dry-run] Normalkan teks soal ter-escape ganda

Flag create-admin:
  -username  (wajib) username admin
  -password  (wajib) password admin
  -name      nama tampilan (default "Administrator")
  -email     email (opsional)
  -password-file  baca password dari berkas (pengganti -password)
  -if-no-users    lewati tanpa galat bila sudah ada pengguna (untuk setup otomatis)

Flag import-legacy:
  -file      (wajib) path berkas dump SQL referensi
`)
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("perintah wajib diisi")
	}

	if args[0] == "healthcheck" {
		return healthcheck(args[1:])
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:            cfg.Postgres.URL,
		MaxConns:       cfg.Postgres.MaxConns,
		MinConns:       cfg.Postgres.MinConns,
		ConnectTimeout: 10 * time.Second,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	switch args[0] {
	case "migrate":
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
		fmt.Println("migrasi selesai")
		return nil
	case "create-admin":
		return createAdmin(ctx, pool, args[1:])
	case "import-legacy":
		return importLegacy(ctx, pool, args[1:])
	case "fix-question-html":
		return fixQuestionHTML(ctx, pool, args[1:])
	default:
		usage()
		return fmt.Errorf("perintah tidak dikenal: %s", args[0])
	}
}

func createAdmin(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	username := fs.String("username", "", "username admin")
	password := fs.String("password", "", "password admin")
	name := fs.String("name", "Administrator", "nama tampilan")
	email := fs.String("email", "", "email admin")
	passwordFile := fs.String("password-file", "", "berkas berisi password admin")
	ifNoUsers := fs.Bool("if-no-users", false, "lewati bila sudah ada pengguna")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *ifNoUsers {
		var n int64
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
			return fmt.Errorf("hitung pengguna: %w", err)
		}
		if n > 0 {
			fmt.Println("sudah ada pengguna; akun admin pertama tidak dibuat lagi")
			return nil
		}
	}
	if *password == "" && *passwordFile != "" {
		b, err := os.ReadFile(*passwordFile)
		if err != nil {
			return fmt.Errorf("baca -password-file: %w", err)
		}
		*password = strings.TrimSpace(string(b))
	}
	if *username == "" || *password == "" {
		return errors.New("-username dan -password wajib diisi")
	}
	if len(*password) < 8 {
		return errors.New("password minimal 8 karakter")
	}

	q := gen.New(pool)

	role, err := q.GetRoleByCode(ctx, "admin")
	if err != nil {
		return fmt.Errorf("cari role admin: %w", err)
	}

	hash, err := auth.HashPassword(*password)
	if err != nil {
		return err
	}

	emailVal := pgtype.Text{}
	if *email != "" {
		emailVal = pgtype.Text{String: *email, Valid: true}
	}

	user, err := q.CreateUser(ctx, gen.CreateUserParams{
		Username:     *username,
		Email:        emailVal,
		Name:         *name,
		PasswordHash: hash,
		RoleID:       role.ID,
		IsActive:     true,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("gagal membuat admin")
		}
		return fmt.Errorf("buat admin: %w", err)
	}

	fmt.Printf("admin dibuat: %s (id=%s)\n", user.Username, user.ID)
	if *passwordFile != "" {
		fmt.Printf("\nLogin pertama di /dapur\n  Username: %s\n  Password: %s\nGanti password setelah login (menu Profil).\n", user.Username, *password)
	}
	return nil
}

// importLegacy mengimpor data master dari dump SQL aplikasi referensi.
func importLegacy(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("import-legacy", flag.ContinueOnError)
	file := fs.String("file", "", "path berkas dump SQL referensi")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return errors.New("-file wajib diisi")
	}
	imp := legacy.NewImporter(pool)
	st, err := imp.Run(ctx, *file)
	if err != nil {
		return err
	}
	fmt.Printf("impor selesai: agama=%d jurusan=%d matpel=%d peserta=%d bank=%d soal=%d dilewati=%d\n",
		st.Religions, st.Majors, st.Subjects, st.Students, st.Banks, st.Questions, st.Skipped)
	return nil
}

// healthcheck memanggil endpoint /healthz server lokal.
func healthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	url := fs.String("url", "http://127.0.0.1:9989/healthz", "URL healthz")
	if err := fs.Parse(args); err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(*url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz mengembalikan %d", resp.StatusCode)
	}
	fmt.Println("sehat")
	return nil
}
