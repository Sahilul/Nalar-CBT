// Package ai menilai jawaban Uraian dan Setuju/Tidak lewat penyedia AI yang
// diatur admin. Ada dua format API: Anthropic (Claude, lewat SDK resmi) dan
// Kompatibel OpenAI (/chat/completions) untuk penyedia lain dan model lokal.
//
// Yang dikirim ke penyedia hanya teks soal, pernyataan, jawaban rujukan,
// pedoman penilaian, dan jawaban siswa. Identitas siswa tidak pernah dikirim.
package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Format API penyedia.
const (
	FormatAnthropic = "anthropic"
	FormatOpenAI    = "openai"
)

// Alamat dan model bawaan format Anthropic.
const (
	DefaultAnthropicURL   = "https://api.anthropic.com"
	DefaultAnthropicModel = "claude-opus-5-5"
)

// Config adalah pengaturan penyedia.
type Config struct {
	Format  string
	BaseURL string
	APIKey  string
	Model   string
	// Timeout membatasi satu permintaan penilaian.
	Timeout time.Duration
}

// Image adalah gambar soal atau jawaban (hanya dikirim bila model bisa
// membaca gambar).
type Image struct {
	MediaType string
	Data      []byte
}

// Request adalah satu jawaban yang dinilai.
type Request struct {
	// Question adalah teks soal (teks biasa).
	Question string
	// Statements adalah pernyataan soal Setuju/Tidak.
	Statements []string
	Reference  string
	Rubric     string
	Answer     string
	// Images berisi gambar soal lebih dulu (sebanyak QuestionImages), lalu
	// gambar jawaban siswa.
	Images         []Image
	QuestionImages int
}

// Result adalah hasil penilaian yang sudah divalidasi.
type Result struct {
	Score  int
	Reason string
	// Flag kosong, atau salah satu FlagX.
	Flag         string
	Model        string
	InputTokens  int64
	OutputTokens int64
	Duration     time.Duration
}

// Sebab jawaban perlu dicek guru.
const (
	FlagInstruction = "perintah_ke_penilai"
	FlagUnreadable  = "tidak_terbaca"
	FlagOffTopic    = "di_luar_topik"
	FlagUnsure      = "ragu"
)

// Grader menilai satu jawaban.
type Grader interface {
	Grade(ctx context.Context, req Request) (Result, error)
}

// New membuat Grader sesuai format. hc boleh nil.
func New(cfg Config, hc *http.Client) (Grader, error) {
	if hc == nil {
		hc = &http.Client{}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.Model = strings.TrimSpace(cfg.Model)
	switch cfg.Format {
	case FormatAnthropic:
		if cfg.BaseURL == "" {
			cfg.BaseURL = DefaultAnthropicURL
		}
		if cfg.Model == "" {
			cfg.Model = DefaultAnthropicModel
		}
		return newAnthropic(cfg, hc), nil
	case FormatOpenAI:
		if cfg.BaseURL == "" {
			return nil, errors.New("alamat API wajib diisi untuk format Kompatibel OpenAI")
		}
		if cfg.Model == "" {
			return nil, errors.New("model wajib diisi untuk format Kompatibel OpenAI")
		}
		return newOpenAI(cfg, hc), nil
	default:
		return nil, fmt.Errorf("format API %q tidak dikenal", cfg.Format)
	}
}

// ValidateBaseURL memeriksa alamat API. Alamat http:// diterima untuk model
// lokal; insecure melaporkannya agar layar bisa memberi peringatan.
func ValidateBaseURL(u string) (insecure bool, err error) {
	u = strings.TrimSpace(u)
	switch {
	case strings.HasPrefix(u, "https://") && len(u) > len("https://"):
		return false, nil
	case strings.HasPrefix(u, "http://") && len(u) > len("http://"):
		return true, nil
	default:
		return false, errors.New("alamat API harus diawali http:// atau https://")
	}
}
