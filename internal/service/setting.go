package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"nalar/internal/db/gen"
)

// ErrSettingInvalid menandai nilai setting tidak valid.
var ErrSettingInvalid = errors.New("nilai setting tidak valid")

// SettingKind adalah tipe nilai setting.
type SettingKind string

// Tipe setting yang didukung.
const (
	SettingText   SettingKind = "text"
	SettingNumber SettingKind = "number"
	SettingBool   SettingKind = "bool"
	SettingColor  SettingKind = "color"
	SettingJSON   SettingKind = "json"
)

// SettingDef adalah definisi satu setting di registry.
type SettingDef struct {
	Key     string      `json:"key"`
	Label   string      `json:"label"`
	Group   string      `json:"group"`
	Kind    SettingKind `json:"kind"`
	Default string      `json:"default"`
	Help    string      `json:"help,omitempty"`
}

// settingRegistry adalah daftar setting bertipe yang dikenal sistem.
var settingRegistry = []SettingDef{
	// Identitas sekolah (F10.2).
	{Key: "school.name", Label: "Nama sekolah", Group: "identitas", Kind: SettingText, Default: ""},
	{Key: "school.city", Label: "Kota", Group: "identitas", Kind: SettingText, Default: ""},
	{Key: "school.address", Label: "Alamat", Group: "identitas", Kind: SettingText, Default: ""},
	{Key: "school.logo", Label: "Logo instansi", Group: "identitas", Kind: SettingText, Default: "", Help: "Unggah gambar PNG/JPG maks. 2 MB, atau isi URL gambar."},
	{Key: "school.header", Label: "Kop cetak", Group: "identitas", Kind: SettingText, Default: "", Help: "Teks kop surat pada cetakan; satu baris per baris kop."},
	{Key: "school.head_name", Label: "Nama kepala sekolah", Group: "identitas", Kind: SettingText, Default: "", Help: "Penanda tangan kartu ujian. Kosong: garis titik-titik untuk ditulis tangan."},
	{Key: "school.head_nip", Label: "NIP kepala sekolah", Group: "identitas", Kind: SettingText, Default: ""},
	{Key: "school.head_title", Label: "Jabatan penanda tangan kartu", Group: "identitas", Kind: SettingText, Default: "Kepala Sekolah", Help: "Mis. Kepala Madrasah."},

	// Tampilan ujian (F10.3).
	{Key: "exam.theme", Label: "Tema ujian", Group: "tampilan", Kind: SettingText, Default: "terang"},
	{Key: "exam.color", Label: "Warna utama", Group: "tampilan", Kind: SettingColor, Default: "#2563eb"},
	{Key: "exam.welcome_text", Label: "Teks sambutan", Group: "tampilan", Kind: SettingText, Default: ""},
	{Key: "exam.finish_text", Label: "Teks selesai", Group: "tampilan", Kind: SettingText, Default: ""},

	// Keamanan (F10.1).
	{Key: "security.login_once", Label: "Login sekali", Group: "keamanan", Kind: SettingBool, Default: "false"},
	{Key: "security.verify_device", Label: "Verifikasi device", Group: "keamanan", Kind: SettingBool, Default: "false"},
	{Key: "security.logout_code", Label: "Kode logout", Group: "keamanan", Kind: SettingText, Default: ""},
	{Key: "security.token_interval_min", Label: "Interval ganti token (menit, 0 = manual)", Group: "keamanan", Kind: SettingNumber, Default: "15"},
	{Key: "security.auto_block", Label: "Auto-block keluar layar", Group: "keamanan", Kind: SettingBool, Default: "false", Help: "Dihitung keluar layar: pindah aplikasi atau tab, menarik panel notifikasi, membuka jendela mengambang atau layar terbagi, dan keluar dari layar penuh."},
	{Key: "security.max_blur", Label: "Maksimal keluar layar", Group: "keamanan", Kind: SettingNumber, Default: "3", Help: "Peserta terblokir saat jumlah keluar melebihi angka ini; 3 berarti terblokir pada keluar ke-4. Buka blokir di Monitor peserta."},
	{Key: "security.fullscreen", Label: "Wajib layar penuh", Group: "keamanan", Kind: SettingBool, Default: "false"},
	{Key: "security.answer_upload", Label: "Izinkan unggah gambar jawaban uraian", Group: "keamanan", Kind: SettingBool, Default: "true"},
	{Key: "security.browser_agents", Label: "Browser diizinkan", Group: "keamanan", Kind: SettingJSON, Default: "[]"},
}

// SettingItem adalah satu setting beserta nilainya.
type SettingItem struct {
	SettingDef
	Value string `json:"value"`
}

// Shortcut adalah shortcut dashboard.
type Shortcut struct {
	ID       uuid.UUID `json:"id"`
	RoleCode string    `json:"role_code"`
	Label    string    `json:"label"`
	Href     string    `json:"href"`
	Icon     string    `json:"icon"`
	Position int32     `json:"position"`
}

// SettingService mengelola setting bertipe.
type SettingService struct {
	q      *gen.Queries
	recent recentCache[string, string]
}

// NewSettingService membuat SettingService.
func NewSettingService(q *gen.Queries) *SettingService {
	return &SettingService{q: q}
}

// Registry mengembalikan definisi semua setting.
func (s *SettingService) Registry() []SettingDef {
	out := make([]SettingDef, len(settingRegistry))
	copy(out, settingRegistry)
	return out
}

// All mengembalikan semua setting dengan nilai tersimpan (atau default).
func (s *SettingService) All(ctx context.Context) ([]SettingItem, error) {
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return nil, err
	}
	stored := map[string]string{}
	for _, r := range rows {
		stored[r.Key] = r.Value
	}
	out := make([]SettingItem, 0, len(settingRegistry))
	for _, def := range settingRegistry {
		val, ok := stored[def.Key]
		if !ok {
			val = def.Default
		}
		out = append(out, SettingItem{SettingDef: def, Value: val})
	}
	return out, nil
}

// Get mengambil satu nilai setting (default bila belum disimpan).
func (s *SettingService) Get(ctx context.Context, key string) (string, error) {
	def, ok := findSetting(key)
	if !ok {
		return "", ErrSettingInvalid
	}
	row, err := s.q.GetSetting(ctx, key)
	if err != nil {
		return def.Default, nil
	}
	return row.Value, nil
}

// Recent seperti Get, tetapi boleh setua recentTTL.
func (s *SettingService) Recent(ctx context.Context, key string) (string, error) {
	return s.recent.load(key, func() (string, error) { return s.Get(ctx, key) })
}

// GetBool mengambil nilai boolean setting.
func (s *SettingService) GetBool(ctx context.Context, key string) bool {
	v, err := s.Get(ctx, key)
	if err != nil {
		return false
	}
	b, _ := strconv.ParseBool(v)
	return b
}

// GetInt mengambil nilai integer setting.
func (s *SettingService) GetInt(ctx context.Context, key string) int {
	v, err := s.Get(ctx, key)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(v)
	return n
}

// Save menyimpan satu setting setelah validasi tipe.
func (s *SettingService) Save(ctx context.Context, key, value string, by uuid.UUID) error {
	def, ok := findSetting(key)
	if !ok {
		return fmt.Errorf("%w: key %q tidak dikenal", ErrSettingInvalid, key)
	}
	if err := validateSetting(def, value); err != nil {
		return err
	}
	var uid pgtype.UUID
	if by != uuid.Nil {
		uid = pgtype.UUID{Bytes: by, Valid: true}
	}
	if err := s.q.UpsertSetting(ctx, gen.UpsertSettingParams{Key: key, Value: value, UpdatedBy: uid}); err != nil {
		return err
	}
	s.recent.drop(key)
	return nil
}

// SaveMany menyimpan banyak setting sekaligus.
func (s *SettingService) SaveMany(ctx context.Context, values map[string]string, by uuid.UUID) error {
	for k, v := range values {
		if err := s.Save(ctx, k, v, by); err != nil {
			return err
		}
	}
	return nil
}

// Shortcuts mengembalikan shortcut dashboard untuk satu role (kosong = semua).
func (s *SettingService) Shortcuts(ctx context.Context, roleCode string) ([]Shortcut, error) {
	rows, err := s.q.ListShortcuts(ctx, roleCode)
	if err != nil {
		return nil, err
	}
	out := make([]Shortcut, 0, len(rows))
	for _, r := range rows {
		out = append(out, Shortcut{
			ID:       r.ID,
			RoleCode: r.RoleCode,
			Label:    r.Label,
			Href:     r.Href,
			Icon:     r.Icon,
			Position: r.Position,
		})
	}
	return out, nil
}

// ValidShortcutHref melaporkan apakah href shortcut adalah alamat di dalam
// aplikasi: diawali "/" tetapi bukan "//" atau "/\" (alamat situs lain).
func ValidShortcutHref(href string) bool {
	if !strings.HasPrefix(href, "/") || strings.HasPrefix(href, "//") || strings.HasPrefix(href, "/\\") {
		return false
	}
	return !strings.ContainsAny(href, " \t\r\n")
}

// AddShortcut menambah shortcut dashboard. Hanya alamat di dalam aplikasi
// (diawali "/") yang diterima.
func (s *SettingService) AddShortcut(ctx context.Context, roleCode, label, href, icon string, position int32) (uuid.UUID, error) {
	href = strings.TrimSpace(href)
	if strings.TrimSpace(label) == "" || href == "" {
		return uuid.Nil, ErrSettingInvalid
	}
	if !ValidShortcutHref(href) {
		return uuid.Nil, fmt.Errorf("%w: alamat shortcut harus diawali / (halaman di aplikasi ini)", ErrSettingInvalid)
	}
	return s.q.CreateShortcut(ctx, gen.CreateShortcutParams{
		RoleCode: roleCode,
		Label:    label,
		Href:     href,
		Icon:     icon,
		Position: position,
	})
}

// DeleteShortcut menghapus shortcut dashboard.
func (s *SettingService) DeleteShortcut(ctx context.Context, id uuid.UUID) error {
	return s.q.DeleteShortcut(ctx, id)
}

// findSetting mencari definisi setting berdasarkan key.
func findSetting(key string) (SettingDef, bool) {
	for _, def := range settingRegistry {
		if def.Key == key {
			return def, true
		}
	}
	return SettingDef{}, false
}

// validateSetting memvalidasi nilai sesuai tipe setting.
func validateSetting(def SettingDef, value string) error {
	switch def.Kind {
	case SettingBool:
		if _, err := strconv.ParseBool(value); err != nil {
			return fmt.Errorf("%w: %s harus boolean", ErrSettingInvalid, def.Key)
		}
	case SettingNumber:
		if _, err := strconv.Atoi(value); err != nil {
			return fmt.Errorf("%w: %s harus angka", ErrSettingInvalid, def.Key)
		}
	case SettingColor:
		if value != "" && !strings.HasPrefix(value, "#") {
			return fmt.Errorf("%w: %s harus warna hex", ErrSettingInvalid, def.Key)
		}
	case SettingJSON:
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s tidak boleh kosong", ErrSettingInvalid, def.Key)
		}
	}
	return nil
}
