package pc

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"nalar/internal/config"
)

// Folder menunjuk letak program dan data Nalar di PC.
type Folder struct {
	Program string
	Data    string
}

// FolderBawaan memakai folder program yang sedang berjalan. Data ada di
// ProgramData supaya tidak ikut terhapus saat program diganti.
func FolderBawaan() (Folder, error) {
	exe, err := os.Executable()
	if err != nil {
		return Folder{}, err
	}
	f := Folder{Program: filepath.Dir(exe), Data: os.Getenv("NALAR_DATA")}
	if f.Data == "" {
		induk := os.Getenv("ProgramData")
		if induk == "" {
			return Folder{}, errors.New("folder data belum ditentukan (NALAR_DATA)")
		}
		f.Data = filepath.Join(induk, "Nalar CBT")
	}
	return f, nil
}

func (f Folder) pg(nama string) string {
	return filepath.Join(f.Program, "pgsql", "bin", nama+namaExe)
}
func (f Folder) redisExe() string    { return filepath.Join(f.Program, "redis", "redis-server"+namaExe) }
func (f Folder) nalar() string       { return filepath.Join(f.Program, "nalar-pc"+namaExe) }
func (f Folder) db() string          { return filepath.Join(f.Data, "db") }
func (f Folder) redis() string       { return filepath.Join(f.Data, "redis") }
func (f Folder) media() string       { return filepath.Join(f.Data, "media") }
func (f Folder) cadangan() string    { return filepath.Join(f.Data, "cadangan") }
func (f Folder) log() string         { return filepath.Join(f.Data, "log") }
func (f Folder) versiLama() string   { return filepath.Join(f.Data, "versi-lama") }
func (f Folder) unduhan() string     { return filepath.Join(f.Data, "unduhan") }
func (f Folder) pengaturan() string  { return filepath.Join(f.Data, "pengaturan.json") }
func (f Folder) galat() string       { return filepath.Join(f.log(), "galat-terakhir.txt") }
func (f Folder) logNalar() string    { return filepath.Join(f.log(), "nalar.log") }
func (f Folder) logPerintah() string { return filepath.Join(f.log(), "perintah.log") }

// Pengaturan adalah isi pengaturan.json: port, rahasia, dan pilihan operator.
type Pengaturan struct {
	Port         int    `json:"port"`
	PortDB       int    `json:"port_db"`
	PortRedis    int    `json:"port_redis"`
	SandiDB      string `json:"sandi_db"`
	SandiRedis   string `json:"sandi_redis"`
	KunciServer  string `json:"kunci_server"`
	TokenMetrics string `json:"token_metrics"`
	// Alamat adalah IP pilihan operator untuk siswa. Kosong berarti otomatis.
	Alamat string `json:"alamat,omitempty"`
	// BolehTidur mengizinkan Windows tidur sendiri saat Nalar menyala.
	BolehTidur bool `json:"boleh_tidur,omitempty"`
	// SalinanCadangan adalah folder kedua untuk cadangan harian.
	SalinanCadangan string `json:"salinan_cadangan,omitempty"`
}

func (f Folder) baca() (Pengaturan, error) {
	var p Pengaturan
	b, err := os.ReadFile(f.pengaturan())
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("pengaturan.json rusak: %w", err)
	}
	return p, nil
}

func (f Folder) simpan(p Pengaturan) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	baru := f.pengaturan() + ".baru"
	if err := os.WriteFile(baru, b, 0o600); err != nil {
		return err
	}
	return os.Rename(baru, f.pengaturan())
}

func acak(n int) string {
	const huruf = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	return acakDari(huruf, n)
}

func acakDari(huruf string, n int) string {
	out := make([]byte, 0, n)
	b := make([]byte, 64)
	batas := byte(256 - 256%len(huruf))
	for len(out) < n {
		_, _ = rand.Read(b)
		for _, x := range b {
			if x < batas && len(out) < n {
				out = append(out, huruf[int(x)%len(huruf)])
			}
		}
	}
	return string(out)
}

// portSitus dicoba berurutan saat pemasangan pertama. Port 80 membuat siswa
// cukup mengetik alamat IP.
var portSitus = []int{80, 8080, 9989, 8989}

func pengaturanBaru() (Pengaturan, error) {
	kunci := make([]byte, 32)
	_, _ = rand.Read(kunci)
	p := Pengaturan{
		SandiDB: acak(32), SandiRedis: acak(32), TokenMetrics: acak(40),
		KunciServer: base64.StdEncoding.EncodeToString(kunci),
	}
	var err error
	if p.Port, err = cariPort("0.0.0.0", portSitus...); err != nil {
		return p, err
	}
	if p.PortDB, err = cariPort("127.0.0.1", 54380, 54381, 54382); err != nil {
		return p, err
	}
	p.PortRedis, err = cariPort("127.0.0.1", 63790, 63791, 63792)
	return p, err
}

func (p Pengaturan) urlDB(nama string) string {
	u := url.URL{
		Scheme: "postgres", User: url.UserPassword(penggunaDB, p.SandiDB),
		Host: "127.0.0.1:" + strconv.Itoa(p.PortDB), Path: "/" + nama, RawQuery: "sslmode=disable",
	}
	return u.String()
}

// konfigurasi menyusun konfigurasi aplikasi yang sama dengan versi VPS.
func (p Pengaturan) konfigurasi(f Folder) (config.Config, error) {
	isi := map[string]string{
		"APP_ENV":            "production",
		"HTTP_HOST":          "0.0.0.0",
		"HTTP_PORT":          strconv.Itoa(p.Port),
		"COOKIE_SECURE":      "false",
		"DATABASE_URL":       p.urlDB(namaDB),
		"DATABASE_MAX_CONNS": "30",
		"DATABASE_MIN_CONNS": "2",
		"REDIS_ADDR":         "127.0.0.1:" + strconv.Itoa(p.PortRedis),
		"REDIS_PASSWORD":     p.SandiRedis,
		"STORAGE_DRIVER":     "local",
		"STORAGE_DIR":        f.media(),
		"METRICS_TOKEN":      p.TokenMetrics,
		"APP_KEY":            p.KunciServer,
		"LAN_ADDRESS":        "auto",
	}
	if p.Alamat != "" {
		isi["LAN_ADDRESS"] = p.Alamat
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		isi["LOG_LEVEL"] = v
	}
	return config.LoadFrom(func(k string) (string, bool) { v, ok := isi[k]; return v, ok })
}
