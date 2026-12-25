// Package config memuat dan memvalidasi konfigurasi dari environment.
//
// Semua nilai dibaca dari environment (boleh dari file .env saat development).
// Nilai yang tidak valid menghasilkan error yang menyebut nama variabelnya,
// sehingga operator sekolah bisa memperbaiki tanpa membaca kode.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment adalah mode jalan aplikasi.
type Environment string

const (
	EnvDevelopment Environment = "development"
	EnvProduction  Environment = "production"
	EnvTest        Environment = "test"
)

// Config adalah konfigurasi lengkap aplikasi.
type Config struct {
	Env      Environment
	LogLevel string
	HTTP     HTTP
	Postgres Postgres
	Redis    Redis
	Storage  Storage
	S3       S3
	Exam     Exam
	Admin    Admin
	// AppKey (APP_KEY) adalah kunci server 32 byte untuk mengenkripsi data
	// rahasia di database, misalnya kunci API penyedia Koreksi AI. Diisi
	// base64. Kosong: fitur yang butuh enkripsi tidak bisa menyimpan rahasia.
	AppKey []byte
}

// Admin berisi pemulihan akun admin (lihat server.ensureAdmin). Akun admin
// pertama dibuat lewat halaman setup awal.
type Admin struct {
	// ResetPassword (ADMIN_RESET_PASSWORD) bila diisi mengganti password akun
	// "admin" setiap server mulai. Dikosongkan lagi setelah bisa login.
	ResetPassword string
}

// Storage memilih tempat menyimpan file media dan lampiran.
type Storage struct {
	// Driver (STORAGE_DRIVER): "s3" (MinIO/S3, bawaan) atau "local" (folder
	// di disk server, untuk satu server tanpa MinIO).
	Driver string
	// Dir (STORAGE_DIR) adalah folder penyimpanan untuk driver "local".
	Dir string
}

// Exam berisi konfigurasi aplikasi peserta.
type Exam struct {
	// FinishText adalah teks custom pada halaman selesai ujian.
	FinishText string
	// ExoSecret adalah kunci rahasia exam browser (QR setup perangkat).
	ExoSecret string
}

// HTTP berisi konfigurasi server HTTP.
type HTTP struct {
	Host            string
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	// MetricsToken (METRICS_TOKEN) bila diisi wajib dikirim sebagai Bearer
	// token untuk mengakses /metrics. Kosong = hanya jaringan internal.
	MetricsToken string
	// TrustedProxies (TRUSTED_PROXIES) adalah daftar IP/CIDR reverse proxy
	// (dipisah koma) yang header X-Forwarded-For-nya dipercaya. Kosong = IP
	// klien diambil dari koneksi langsung (deploy LAN tanpa proxy).
	TrustedProxies []string
	// PlainHTTP (COOKIE_SECURE=false) mengizinkan login lewat http:// di mode
	// produksi, untuk server yang diakses lewat IP tanpa domain.
	PlainHTTP bool
	// LANAddress (LAN_ADDRESS) dipakai varian PC: "auto" atau satu IP. Bila
	// admin membuka situs lewat localhost atau nama komputer, alamat untuk
	// siswa (QR, kartu ujian) diganti ke IP jaringan lokal. Kosong = memakai
	// alamat yang dibuka admin.
	LANAddress string
}

// Addr mengembalikan alamat listen, mis. "0.0.0.0:9989".
func (h HTTP) Addr() string {
	return fmt.Sprintf("%s:%d", h.Host, h.Port)
}

// Postgres berisi konfigurasi koneksi database.
type Postgres struct {
	URL             string
	ReplicaURL      string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// Redis berisi konfigurasi koneksi Redis.
type Redis struct {
	Addr     string
	Password string
	DB       int
}

// S3 berisi konfigurasi object storage (MinIO/S3).
type S3 struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
	Region    string
}

// Default mengembalikan konfigurasi default untuk development.
func Default() Config {
	return Config{
		Env:      EnvDevelopment,
		LogLevel: "info",
		HTTP: HTTP{
			Host:            "0.0.0.0",
			Port:            9989,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    30 * time.Second,
			IdleTimeout:     120 * time.Second,
			ShutdownTimeout: 15 * time.Second,
		},
		Postgres: Postgres{ //nolint:gosec // DSN bawaan development; produksi mengisi DATABASE_URL
			URL:             "postgres://nalar:nalar@localhost:5435/nalar?sslmode=disable",
			MaxConns:        20,
			MinConns:        2,
			MaxConnLifetime: time.Hour,
			MaxConnIdleTime: 30 * time.Minute,
		},
		Redis: Redis{
			Addr: "localhost:6380",
			DB:   0,
		},
		Storage: Storage{
			Driver: "s3",
			Dir:    "/data/media",
		},
		S3: S3{
			Endpoint:  "localhost:9010",
			AccessKey: "nalar",
			SecretKey: "nalar-secret",
			Bucket:    "nalar",
			UseSSL:    false,
			Region:    "us-east-1",
		},
		Exam: Exam{ //nolint:gosec // ExoSecret bawaan development; produksi mengisi EXAM_EXO_SECRET
			FinishText: "Terima kasih sudah mengerjakan dengan jujur.",
			ExoSecret:  "nalar-exo-secret",
		},
	}
}

// Load membaca konfigurasi dari environment, memakai Default() sebagai dasar.
// Setiap pengaturan juga bisa diisi lewat berkas dengan akhiran _FILE (lihat
// withFiles).
func Load() (Config, error) {
	var fileErrs []error
	cfg, err := LoadFrom(withFiles(os.LookupEnv, os.ReadFile, &fileErrs))
	if len(fileErrs) > 0 {
		// Galat berkas disebut lebih dulu: galat lain (mis. DATABASE_URL
		// bawaan) biasanya hanya akibatnya.
		return Config{}, errors.Join(append(fileErrs, err)...)
	}
	return cfg, err
}

// withFiles membungkus lookup: bila KEY kosong atau tidak diisi tetapi
// KEY_FILE diisi, nilai KEY dibaca dari berkas itu (spasi dan baris baru di
// ujung dibuang). Dipakai docker-compose.yml, yang membuat password database
// dan token metrics secara acak saat pertama kali dijalankan dan menyimpannya
// di berkas. Berkas yang tidak bisa dibaca dicatat di errs, bukan diabaikan.
func withFiles(lookup func(string) (string, bool), readFile func(string) ([]byte, error), errs *[]error) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := lookup(key)
		if ok && v != "" {
			return v, true
		}
		path, fok := lookup(key + "_FILE")
		if !fok || strings.TrimSpace(path) == "" {
			return v, ok
		}
		b, err := readFile(strings.TrimSpace(path))
		if err != nil {
			if errs != nil {
				*errs = append(*errs, fmt.Errorf("%s_FILE: berkas %q tidak bisa dibaca: %w", key, strings.TrimSpace(path), err))
			}
			return "", false
		}
		return strings.TrimSpace(string(b)), true
	}
}

// parseAppKey membaca APP_KEY: base64 (dengan atau tanpa padding) dari tepat
// 32 byte.
func parseAppKey(v string) ([]byte, error) {
	v = strings.TrimSpace(v)
	key, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(v)
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("APP_KEY: harus base64 dari 32 byte acak (buat dengan: head -c 32 /dev/urandom | base64)")
	}
	return key, nil
}

// parseTrustedProxies memecah TRUSTED_PROXIES (dipisah koma) dan memastikan
// tiap isian berupa IP atau CIDR.
func parseTrustedProxies(v string) ([]string, error) {
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err != nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES: %q bukan CIDR valid (contoh 172.16.0.0/12)", p)
			}
		} else if net.ParseIP(p) == nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q bukan IP valid", p)
		}
		out = append(out, p)
	}
	return out, nil
}

// LoadFrom membaca konfigurasi memakai fungsi lookup tertentu (untuk test).
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	cfg := Default()
	var errs []error

	if v, ok := lookup("APP_ENV"); ok {
		switch Environment(strings.ToLower(v)) {
		case EnvDevelopment, EnvProduction, EnvTest:
			cfg.Env = Environment(strings.ToLower(v))
		default:
			errs = append(errs, fmt.Errorf("APP_ENV: nilai %q tidak dikenal (pilihan: development, production, test)", v))
		}
	}

	if v, ok := lookup("LOG_LEVEL"); ok {
		switch strings.ToLower(v) {
		case "debug", "info", "warn", "error":
			cfg.LogLevel = strings.ToLower(v)
		default:
			errs = append(errs, fmt.Errorf("LOG_LEVEL: nilai %q tidak dikenal (pilihan: debug, info, warn, error)", v))
		}
	}

	if v, ok := lookup("HTTP_HOST"); ok {
		cfg.HTTP.Host = v
	}
	if v, ok := lookup("HTTP_PORT"); ok {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("HTTP_PORT: %q bukan port valid (1-65535)", v))
		} else {
			cfg.HTTP.Port = port
		}
	}

	if v, ok := lookup("DATABASE_URL"); ok {
		cfg.Postgres.URL = v
	}
	if v, ok := lookup("DATABASE_REPLICA_URL"); ok {
		cfg.Postgres.ReplicaURL = v
	}
	if v, ok := lookup("DATABASE_MAX_CONNS"); ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("DATABASE_MAX_CONNS: %q bukan bilangan bulat positif", v))
		} else {
			cfg.Postgres.MaxConns = int32(n)
		}
	}
	if v, ok := lookup("DATABASE_MIN_CONNS"); ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("DATABASE_MIN_CONNS: %q bukan bilangan bulat >= 0", v))
		} else {
			cfg.Postgres.MinConns = int32(n)
		}
	}

	if v, ok := lookup("REDIS_ADDR"); ok {
		cfg.Redis.Addr = v
	}
	if v, ok := lookup("REDIS_PASSWORD"); ok {
		cfg.Redis.Password = v
	}
	if v, ok := lookup("REDIS_DB"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("REDIS_DB: %q bukan bilangan bulat >= 0", v))
		} else {
			cfg.Redis.DB = n
		}
	}

	if v, ok := lookup("STORAGE_DRIVER"); ok {
		cfg.Storage.Driver = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := lookup("STORAGE_DIR"); ok {
		cfg.Storage.Dir = v
	}
	if v, ok := lookup("S3_ENDPOINT"); ok {
		cfg.S3.Endpoint = v
	}
	if v, ok := lookup("S3_ACCESS_KEY"); ok {
		cfg.S3.AccessKey = v
	}
	if v, ok := lookup("S3_SECRET_KEY"); ok {
		cfg.S3.SecretKey = v
	}
	if v, ok := lookup("S3_BUCKET"); ok {
		cfg.S3.Bucket = v
	}
	if v, ok := lookup("S3_USE_SSL"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("S3_USE_SSL: %q bukan boolean (true/false)", v))
		} else {
			cfg.S3.UseSSL = b
		}
	}
	if v, ok := lookup("S3_REGION"); ok {
		cfg.S3.Region = v
	}

	if v, ok := lookup("METRICS_TOKEN"); ok {
		cfg.HTTP.MetricsToken = v
	}
	if v, ok := lookup("TRUSTED_PROXIES"); ok {
		proxies, err := parseTrustedProxies(v)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.HTTP.TrustedProxies = proxies
		}
	}

	if v, ok := lookup("LAN_ADDRESS"); ok {
		v = strings.TrimSpace(v)
		if v != "" && v != "auto" && net.ParseIP(v) == nil {
			errs = append(errs, fmt.Errorf("LAN_ADDRESS: %q bukan IP valid (atau isi auto)", v))
		} else {
			cfg.HTTP.LANAddress = v
		}
	}

	if v, ok := lookup("COOKIE_SECURE"); ok && strings.TrimSpace(v) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			errs = append(errs, fmt.Errorf("COOKIE_SECURE: %q bukan boolean (true/false)", v))
		} else {
			cfg.HTTP.PlainHTTP = !b
		}
	}

	if v, ok := lookup("APP_KEY"); ok && strings.TrimSpace(v) != "" {
		key, err := parseAppKey(v)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.AppKey = key
		}
	}

	if v, ok := lookup("ADMIN_RESET_PASSWORD"); ok {
		cfg.Admin.ResetPassword = strings.TrimSpace(v)
	}

	if v, ok := lookup("EXAM_FINISH_TEXT"); ok {
		cfg.Exam.FinishText = v
	}
	if v, ok := lookup("EXAM_EXO_SECRET"); ok {
		cfg.Exam.ExoSecret = v
	}

	if err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate memeriksa konsistensi konfigurasi.
func (c Config) Validate() error {
	var errs []error

	if c.HTTP.Port < 1 || c.HTTP.Port > 65535 {
		errs = append(errs, fmt.Errorf("HTTP_PORT: %d di luar rentang 1-65535", c.HTTP.Port))
	}
	if c.Postgres.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL: wajib diisi"))
	} else if u, err := url.Parse(c.Postgres.URL); err != nil {
		errs = append(errs, fmt.Errorf("DATABASE_URL: %w", err))
	} else if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		errs = append(errs, fmt.Errorf("DATABASE_URL: skema %q tidak didukung (pakai postgres://)", u.Scheme))
	}
	if c.Postgres.MinConns > c.Postgres.MaxConns {
		errs = append(errs, fmt.Errorf("DATABASE_MIN_CONNS (%d) tidak boleh lebih besar dari DATABASE_MAX_CONNS (%d)",
			c.Postgres.MinConns, c.Postgres.MaxConns))
	}
	if c.Redis.Addr == "" {
		errs = append(errs, errors.New("REDIS_ADDR: wajib diisi"))
	}
	switch c.Storage.Driver {
	case "s3":
		if c.S3.Bucket == "" {
			errs = append(errs, errors.New("S3_BUCKET: wajib diisi"))
		}
	case "local":
		if strings.TrimSpace(c.Storage.Dir) == "" {
			errs = append(errs, errors.New("STORAGE_DIR: wajib diisi untuk STORAGE_DRIVER=local"))
		}
	default:
		errs = append(errs, fmt.Errorf("STORAGE_DRIVER: %q tidak dikenal (pakai s3 atau local)", c.Storage.Driver))
	}

	return errors.Join(errs...)
}

// IsProduction melaporkan apakah aplikasi berjalan di mode produksi.
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// HTTPSOnly melaporkan apakah situs hanya dibuka lewat https://, sehingga
// cookie login diberi tanda Secure.
func (c Config) HTTPSOnly() bool { return c.IsProduction() && !c.HTTP.PlainHTTP }
