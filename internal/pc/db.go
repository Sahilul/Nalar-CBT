package pc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	namaDB     = "nalar"
	penggunaDB = "nalar"
	// versiDB adalah versi besar PostgreSQL. Data dari versi besar lain tidak
	// bisa dibuka langsung.
	versiDB = "16"
)

// alat menjalankan program bawaan PostgreSQL dan mengembalikan keluarannya bila
// gagal.
func (f Folder) alat(ctx context.Context, p Pengaturan, nama string, args ...string) error {
	cmd := exec.CommandContext(ctx, f.pg(nama), args...) //nolint:gosec // program bawaan pemasangan
	cmd.Env = append(os.Environ(),
		"PGPASSWORD="+p.SandiDB, "PGHOST=127.0.0.1", "PGPORT="+strconv.Itoa(p.PortDB),
		"PGUSER="+penggunaDB, "PGCLIENTENCODING=UTF8")
	aturProses(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		teks := strings.TrimSpace(string(out))
		if len(teks) > 1500 {
			teks = teks[len(teks)-1500:]
		}
		return fmt.Errorf("%s: %w: %s", nama, err, teks)
	}
	return nil
}

func (f Folder) dbAda() bool {
	_, err := os.Stat(filepath.Join(f.db(), "PG_VERSION"))
	return err == nil
}

// buatDB membuat folder database baru.
func (f Folder) buatDB(ctx context.Context, p Pengaturan) error {
	sandi := filepath.Join(f.db()+"-sandi", "sandi.txt")
	defer func() { _ = os.RemoveAll(filepath.Dir(sandi)) }()
	if err := os.WriteFile(sandi, []byte(p.SandiDB), 0o600); err != nil {
		return err
	}
	return f.alat(ctx, p, "initdb", "-D", f.db(), "-U", penggunaDB, "-E", "UTF8", "--locale=C",
		"--auth=scram-sha-256", "--pwfile="+sandi)
}

// aturDB menulis setelan database sesuai memori PC.
func (f Folder) aturDB(p Pengaturan) error {
	mb := memoriMB()
	bersama := min(max(mb/8, 128), 1024)
	isi := strings.Join([]string{
		"# Ditulis Nalar CBT. Berkas ini ditimpa setiap update.",
		"listen_addresses = '127.0.0.1'",
		"port = " + strconv.Itoa(p.PortDB),
		"max_connections = 100",
		fmt.Sprintf("shared_buffers = %dMB", bersama),
		fmt.Sprintf("effective_cache_size = %dMB", max(mb/2, 512)),
		"work_mem = 8MB",
		"maintenance_work_mem = 64MB",
		"max_wal_size = 1GB",
		"wal_compression = on",
		"jit = off",
		"lc_messages = 'C'",
		"logging_collector = on",
		"log_directory = 'log'",
		"log_filename = 'postgresql-%a.log'",
		"log_rotation_age = 1d",
		"log_truncate_on_rotation = on",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(f.db(), "nalar.conf"), []byte(isi), 0o600); err != nil {
		return err
	}
	utama := filepath.Join(f.db(), "postgresql.conf")
	b, err := os.ReadFile(utama) //nolint:gosec // path dari pemasangan
	if err != nil {
		return err
	}
	const muat = "include = 'nalar.conf'"
	if strings.Contains(string(b), muat) {
		return nil
	}
	return os.WriteFile(utama, append(b, []byte("\n"+muat+"\n")...), 0o600) //nolint:gosec // path dari pemasangan
}

func (p Pengaturan) sambung(ctx context.Context, nama string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(p.urlDB(nama))
	if err != nil {
		return nil, err
	}
	cfg.ConnectTimeout = 5 * time.Second
	return pgx.ConnectConfig(ctx, cfg)
}

// tungguDB menunggu database menerima koneksi. Setelah listrik mati, database
// memulihkan diri dulu dan itu bisa memakan waktu.
func (p Pengaturan) tungguDB(ctx context.Context, batas time.Duration) error {
	ctx, batal := context.WithTimeout(ctx, batas)
	defer batal()
	for {
		c, err := p.sambung(ctx, "postgres")
		if err == nil {
			_ = c.Close(ctx)
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("database tidak menjawab: %w", err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (p Pengaturan) jalankanSQL(ctx context.Context, nama string, perintah ...string) error {
	c, err := p.sambung(ctx, nama)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(ctx) }()
	for _, s := range perintah {
		if _, err := c.Exec(ctx, s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	return nil
}

func (p Pengaturan) pastikanDB(ctx context.Context) error {
	c, err := p.sambung(ctx, "postgres")
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(ctx) }()
	var ada bool
	if err := c.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", namaDB).Scan(&ada); err != nil {
		return err
	}
	if ada {
		return nil
	}
	_, err = c.Exec(ctx, "CREATE DATABASE "+namaDB)
	return err
}

// siswaAktif menghitung siswa yang sedang mengerjakan ujian.
func (p Pengaturan) siswaAktif(ctx context.Context) (int, error) {
	c, err := p.sambung(ctx, namaDB)
	if err != nil {
		return 0, err
	}
	defer func() { _ = c.Close(ctx) }()
	var ada bool
	if err := c.QueryRow(ctx, "SELECT to_regclass('public.exam_attempts') IS NOT NULL").Scan(&ada); err != nil || !ada {
		return 0, err
	}
	var n int
	err = c.QueryRow(ctx, "SELECT count(*) FROM exam_attempts WHERE status IN ('in_progress','transition') AND deadline_at > now()").Scan(&n)
	return n, err
}

var errVersiDB = errors.New("database dibuat oleh versi PostgreSQL lain")

func (f Folder) cekVersiDB() error {
	b, err := os.ReadFile(filepath.Join(f.db(), "PG_VERSION"))
	if err != nil {
		return err
	}
	if v := strings.TrimSpace(string(b)); v != versiDB {
		return fmt.Errorf("%w (%s, yang dibutuhkan %s)", errVersiDB, v, versiDB)
	}
	return nil
}
