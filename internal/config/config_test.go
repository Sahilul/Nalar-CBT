package config

import (
	"os"
	"strings"
	"testing"
)

// envMap membuat fungsi lookup dari map, meniru os.LookupEnv.
func envMap(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(envMap(nil))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.Env != EnvDevelopment {
		t.Errorf("Env = %q, want %q", cfg.Env, EnvDevelopment)
	}
	if cfg.HTTP.Port != 9989 {
		t.Errorf("HTTP.Port = %d, want 9989", cfg.HTTP.Port)
	}
	if got, want := cfg.HTTP.Addr(), "0.0.0.0:9989"; got != want {
		t.Errorf("HTTP.Addr() = %q, want %q", got, want)
	}
	if cfg.Redis.Addr != "localhost:6380" {
		t.Errorf("Redis.Addr = %q, want localhost:6380", cfg.Redis.Addr)
	}
	if cfg.Postgres.URL == "" {
		t.Error("Postgres.URL kosong")
	}
	if cfg.S3.Bucket == "" {
		t.Error("S3.Bucket kosong")
	}
}

func TestLoadOverride(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{
		"APP_ENV":            "production",
		"LOG_LEVEL":          "debug",
		"HTTP_HOST":          "127.0.0.1",
		"HTTP_PORT":          "8080",
		"DATABASE_URL":       "postgres://u:p@db:5432/nalar?sslmode=disable",
		"DATABASE_MAX_CONNS": "50",
		"DATABASE_MIN_CONNS": "5",
		"REDIS_ADDR":         "redis:6379",
		"REDIS_PASSWORD":     "rahasia",
		"REDIS_DB":           "15",
		"S3_ENDPOINT":        "minio:9000",
		"S3_ACCESS_KEY":      "ak",
		"S3_SECRET_KEY":      "sk",
		"S3_BUCKET":          "bucket",
		"S3_USE_SSL":         "true",
		"S3_REGION":          "ap-southeast-1",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if !cfg.IsProduction() {
		t.Errorf("IsProduction() = false, want true")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if got, want := cfg.HTTP.Addr(), "127.0.0.1:8080"; got != want {
		t.Errorf("HTTP.Addr() = %q, want %q", got, want)
	}
	if cfg.Postgres.MaxConns != 50 || cfg.Postgres.MinConns != 5 {
		t.Errorf("Postgres conns = %d/%d, want 50/5", cfg.Postgres.MinConns, cfg.Postgres.MaxConns)
	}
	if cfg.Redis.DB != 15 || cfg.Redis.Password != "rahasia" {
		t.Errorf("Redis = %+v, want DB 15 + password", cfg.Redis)
	}
	if !cfg.S3.UseSSL || cfg.S3.Region != "ap-southeast-1" {
		t.Errorf("S3 = %+v, want UseSSL true + region", cfg.S3)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantSub string
	}{
		{"env tidak dikenal", map[string]string{"APP_ENV": "staging"}, "APP_ENV"},
		{"log level salah", map[string]string{"LOG_LEVEL": "verbose"}, "LOG_LEVEL"},
		{"port bukan angka", map[string]string{"HTTP_PORT": "abc"}, "HTTP_PORT"},
		{"port di luar rentang", map[string]string{"HTTP_PORT": "70000"}, "HTTP_PORT"},
		{"max conns nol", map[string]string{"DATABASE_MAX_CONNS": "0"}, "DATABASE_MAX_CONNS"},
		{"min > max", map[string]string{"DATABASE_MAX_CONNS": "2", "DATABASE_MIN_CONNS": "5"}, "DATABASE_MIN_CONNS"},
		{"redis db negatif", map[string]string{"REDIS_DB": "-1"}, "REDIS_DB"},
		{"s3 ssl salah", map[string]string{"S3_USE_SSL": "ya"}, "S3_USE_SSL"},
		{"database url kosong", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL"},
		{"database url skema salah", map[string]string{"DATABASE_URL": "mysql://x/y"}, "DATABASE_URL"},
		{"redis addr kosong", map[string]string{"REDIS_ADDR": ""}, "REDIS_ADDR"},
		{"s3 bucket kosong", map[string]string{"S3_BUCKET": ""}, "S3_BUCKET"},
		{"app key bukan base64", map[string]string{"APP_KEY": "bukan base64!"}, "APP_KEY"},
		{"app key terlalu pendek", map[string]string{"APP_KEY": "c2luZ2thdA=="}, "APP_KEY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadFrom(envMap(tt.env))
			if err == nil {
				t.Fatalf("LoadFrom() error = nil, want error mengandung %q", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("error = %q, want mengandung %q", err.Error(), tt.wantSub)
			}
		})
	}
}

func TestValidateMultipleErrors(t *testing.T) {
	_, err := LoadFrom(envMap(map[string]string{
		"HTTP_PORT":    "0",
		"REDIS_ADDR":   "",
		"S3_BUCKET":    "",
		"DATABASE_URL": "",
	}))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want error")
	}
	msg := err.Error()
	for _, want := range []string{"HTTP_PORT", "REDIS_ADDR", "S3_BUCKET", "DATABASE_URL"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error tidak menyebut %q: %s", want, msg)
		}
	}
}

func TestWithFiles(t *testing.T) {
	files := map[string]string{"/run/nalar/database_url": "postgres://u:p@db:5432/n?sslmode=disable\n"}
	read := func(path string) ([]byte, error) {
		v, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(v), nil
	}
	var errs []error
	lookup := withFiles(envMap(map[string]string{
		"DATABASE_URL_FILE":  "/run/nalar/database_url",
		"S3_SECRET_KEY":      "dari-env",
		"S3_SECRET_KEY_FILE": "/run/nalar/tidak-dipakai",
		"REDIS_ADDR_FILE":    "/run/nalar/tidak-ada",
		"METRICS_TOKEN":      "",
		"METRICS_TOKEN_FILE": "/run/nalar/database_url",
	}), read, &errs)

	if v, ok := lookup("DATABASE_URL"); !ok || v != "postgres://u:p@db:5432/n?sslmode=disable" {
		t.Fatalf("DATABASE_URL = %q, %v; mau isi berkas tanpa baris baru", v, ok)
	}
	if v, _ := lookup("S3_SECRET_KEY"); v != "dari-env" {
		t.Fatalf("S3_SECRET_KEY = %q; env harus menang atas _FILE", v)
	}
	if v, _ := lookup("METRICS_TOKEN"); v == "" {
		t.Fatal("METRICS_TOKEN kosong di env harus diisi dari _FILE")
	}
	if len(errs) != 0 {
		t.Fatalf("belum ada berkas gagal dibaca, errs = %v", errs)
	}
	if _, ok := lookup("REDIS_ADDR"); ok {
		t.Fatal("REDIS_ADDR: berkas tidak ada harus dianggap tidak diisi")
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "REDIS_ADDR_FILE") {
		t.Fatalf("berkas tidak terbaca harus dicatat sebagai galat, errs = %v", errs)
	}
	if _, ok := lookup("LOG_LEVEL"); ok {
		t.Fatal("LOG_LEVEL: tanpa env dan _FILE harus tidak diisi")
	}
}

func TestTrustedProxies(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{"TRUSTED_PROXIES": " 10.0.0.0/8, 172.16.0.0/12 ,,192.168.1.5"}))
	if err != nil {
		t.Fatalf("TRUSTED_PROXIES valid ditolak: %v", err)
	}
	want := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.1.5"}
	if strings.Join(cfg.HTTP.TrustedProxies, "|") != strings.Join(want, "|") {
		t.Fatalf("TrustedProxies = %v, mau %v", cfg.HTTP.TrustedProxies, want)
	}
	if cfg, _ := LoadFrom(envMap(nil)); len(cfg.HTTP.TrustedProxies) != 0 {
		t.Fatal("bawaan TRUSTED_PROXIES harus kosong")
	}
	if _, err := LoadFrom(envMap(map[string]string{"TRUSTED_PROXIES": "traefik"})); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatalf("isian bukan IP/CIDR harus ditolak, err = %v", err)
	}
}

func TestStorageDriver(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{"STORAGE_DRIVER": "local", "STORAGE_DIR": "/data/media", "S3_BUCKET": ""}))
	if err != nil {
		t.Fatalf("local tanpa bucket harus lolos: %v", err)
	}
	if cfg.Storage.Driver != "local" || cfg.Storage.Dir != "/data/media" {
		t.Fatalf("storage = %+v", cfg.Storage)
	}
	if _, err := LoadFrom(envMap(map[string]string{"STORAGE_DRIVER": "ftp"})); err == nil {
		t.Fatal("driver tidak dikenal harus ditolak")
	}
	if _, err := LoadFrom(envMap(map[string]string{"STORAGE_DRIVER": "local", "STORAGE_DIR": " "})); err == nil {
		t.Fatal("local tanpa folder harus ditolak")
	}
}

func TestAppKey(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{}))
	if err != nil || cfg.AppKey != nil {
		t.Fatalf("tanpa APP_KEY: key=%v err=%v", cfg.AppKey, err)
	}
	// 32 byte 0x01, dengan dan tanpa padding, dengan baris baru dari berkas.
	for _, v := range []string{
		"AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=",
		"AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE",
		"AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=\n",
	} {
		cfg, err := LoadFrom(envMap(map[string]string{"APP_KEY": v}))
		if err != nil || len(cfg.AppKey) != 32 || cfg.AppKey[0] != 1 {
			t.Errorf("APP_KEY %q: key=%v err=%v", v, cfg.AppKey, err)
		}
	}
}

func TestCookieSecure(t *testing.T) {
	prod := func(v string) map[string]string {
		return map[string]string{
			"APP_ENV":        "production",
			"DATABASE_URL":   "postgres://u:p@db:5432/nalar?sslmode=disable",
			"STORAGE_DRIVER": "local",
			"COOKIE_SECURE":  v,
		}
	}
	for v, want := range map[string]bool{"": true, "true": true, "false": false} {
		cfg, err := LoadFrom(envMap(prod(v)))
		if err != nil {
			t.Fatalf("COOKIE_SECURE=%q: %v", v, err)
		}
		if got := cfg.HTTPSOnly(); got != want {
			t.Errorf("COOKIE_SECURE=%q: HTTPSOnly() = %v, want %v", v, got, want)
		}
	}
	if _, err := LoadFrom(envMap(prod("mungkin"))); err == nil {
		t.Error("COOKIE_SECURE yang bukan boolean harus ditolak")
	}
}
