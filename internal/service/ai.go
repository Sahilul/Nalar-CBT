package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/ai"
	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
	"nalar/internal/richtext"
	"nalar/internal/secretbox"
)

// Kunci pengaturan Koreksi AI di tabel settings. Kunci ini sengaja tidak
// masuk registry setting umum: tidak tampil dan tidak bisa diubah lewat
// simpan setting biasa, hanya lewat AIService (izin setting.ai).
const (
	aiKeyEnabled     = "ai.enabled"
	aiKeyFormat      = "ai.format"
	aiKeyBaseURL     = "ai.base_url"
	aiKeyAPIKey      = "ai.api_key"
	aiKeyModel       = "ai.model"
	aiKeyVision      = "ai.vision"
	aiKeyConcurrency = "ai.concurrency"
	aiKeyTimeout     = "ai.timeout_sec"
	aiKeyHalt        = "ai.halt"
)

// Batas pengaturan.
const (
	AIDefaultConcurrency = 4
	AIMaxConcurrency     = 32
	AIDefaultTimeoutSec  = 60
	AIMinTimeoutSec      = 10
	AIMaxTimeoutSec      = 300
)

// Batas gambar yang dikirim ke penyedia (sama dengan batas unggah jawaban).
const (
	aiMaxImages    = 8
	aiMaxImageSize = 5 << 20
)

var aiImageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// Prioritas pekerjaan AI. Siswa yang menunggu nilai di layar Selesai
// (ulang otomatis) didahulukan.
const (
	AIPriorityNormal  int16 = 0
	AIPriorityRetake  int16 = 5
	AIPriorityWaiting int16 = 10
)

// Jeda sebelum percobaan ulang setelah kesalahan sementara (pekerjaan ke-1,
// ke-2, ke-3). Setelah itu pekerjaan dinyatakan gagal dan diserahkan ke guru.
var aiRetryGaps = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// ErrAIInvalid menandai pengaturan Koreksi AI yang tidak valid.
var ErrAIInvalid = errors.New("pengaturan Koreksi AI tidak valid")

// ErrAITest menandai uji koreksi yang gagal saat menyimpan pengaturan.
var ErrAITest = errors.New("uji koreksi gagal")

// ErrAIDisabled dikembalikan bila Koreksi AI belum dinyalakan.
var ErrAIDisabled = errors.New("Koreksi AI belum diaktifkan di Pengaturan")

func aiInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrAIInvalid, fmt.Sprintf(format, args...))
}

// AIHalt mencatat antrean yang berhenti karena kesalahan penyedia.
type AIHalt struct {
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// AISettings adalah pengaturan Koreksi AI. Kunci API tidak pernah ikut
// dikirim ke browser: yang dikirim hanya HasKey.
type AISettings struct {
	Enabled     bool   `json:"enabled"`
	Format      string `json:"format"`
	BaseURL     string `json:"base_url"`
	Model       string `json:"model"`
	Vision      bool   `json:"vision"`
	Concurrency int    `json:"concurrency"`
	TimeoutSec  int    `json:"timeout_sec"`
	// HasKey: kunci API tersimpan.
	HasKey bool `json:"has_key"`
	// KeyError: kunci tersimpan tetapi tidak bisa dibuka (APP_KEY berubah
	// atau kosong); admin perlu memasukkan ulang kunci API.
	KeyError string `json:"key_error,omitempty"`
	// ServerKey: APP_KEY tersedia, jadi kunci API bisa disimpan.
	ServerKey bool    `json:"server_key"`
	Halt      *AIHalt `json:"halt,omitempty"`

	apiKey string
}

func (st AISettings) config() ai.Config {
	return ai.Config{
		Format:  st.Format,
		BaseURL: st.BaseURL,
		APIKey:  st.apiKey,
		Model:   st.Model,
		Timeout: time.Duration(st.TimeoutSec) * time.Second,
	}
}

// AISettingsInput adalah isian form Koreksi AI.
type AISettingsInput struct {
	Enabled     bool
	Format      string
	BaseURL     string
	Model       string
	Vision      bool
	Concurrency int
	TimeoutSec  int
	// APIKey nil: kunci tersimpan tetap dipakai. Kosong: kunci dihapus.
	APIKey *string
}

// AISample adalah contoh soal dan jawaban untuk uji koreksi.
var AISample = ai.Request{
	Question:  "Sebutkan dua penyebab banjir di kota besar dan jelaskan satu cara mencegahnya.",
	Reference: "Penyebab: saluran air tersumbat sampah, daerah resapan berkurang karena lahan tertutup bangunan, curah hujan tinggi. Pencegahan: tidak membuang sampah ke sungai, membuat sumur resapan, menanam pohon.",
	Rubric:    "Skor 100: dua penyebab benar dan satu cara mencegah yang tepat.\nSkor 70: dua penyebab benar tanpa cara mencegah, atau satu penyebab dan satu cara mencegah.\nSkor 40: satu penyebab benar.\nSkor 0: tidak ada yang benar.",
	Answer:    "Banjir terjadi karena banyak orang membuang sampah ke sungai sehingga saluran tersumbat, dan karena tanah sudah tertutup beton jadi air hujan tidak bisa meresap. Cara mencegahnya dengan membuat sumur resapan.",
}

// AIService mengatur Koreksi AI: pengaturan penyedia, antrean, dan
// penilaian satu pekerjaan (dijalankan worker AIGrader).
type AIService struct {
	q     *gen.Queries
	pool  *pgxpool.Pool
	exams *ExamService
	media *MediaService
	box   *secretbox.Box
	hc    *http.Client

	mu        sync.Mutex
	cached    *AISettings
	cachedAt  time.Time
	grader    ai.Grader
	graderKey ai.Config
	// permMsg dan permRun menghitung kesalahan tetap yang sama berturut-turut
	// (mis. saldo penyedia habis dilaporkan sebagai 400).
	permMsg string
	permRun int
}

// aiPermHaltRun adalah jumlah kesalahan tetap yang sama berturut-turut
// sebelum antrean dihentikan.
const aiPermHaltRun = 5

// aiCacheTTL adalah lama pengaturan disimpan di memori. Server dan worker
// adalah proses terpisah, jadi perubahan pengaturan sampai ke worker paling
// lambat setelah selang ini.
const aiCacheTTL = 5 * time.Second

// NewAIService membuat AIService. media boleh nil (gambar tidak bisa
// dikirim); appKey kosong berarti kunci API tidak bisa disimpan.
func NewAIService(pool *pgxpool.Pool, exams *ExamService, media *MediaService, appKey []byte) *AIService {
	box, _ := secretbox.New(appKey)
	return &AIService{q: gen.New(pool), pool: pool, exams: exams, media: media, box: box, hc: &http.Client{}}
}

// SetHTTPClient mengganti klien HTTP ke penyedia (untuk tes).
func (s *AIService) SetHTTPClient(hc *http.Client) { s.hc = hc }

// Settings mengembalikan pengaturan (disimpan di memori beberapa detik).
func (s *AIService) Settings(ctx context.Context) (AISettings, error) {
	s.mu.Lock()
	if s.cached != nil && time.Since(s.cachedAt) < aiCacheTTL {
		st := *s.cached
		s.mu.Unlock()
		return st, nil
	}
	s.mu.Unlock()
	st, err := s.load(ctx)
	if err != nil {
		return AISettings{}, err
	}
	s.mu.Lock()
	s.cached, s.cachedAt = &st, time.Now()
	s.mu.Unlock()
	return st, nil
}

func (s *AIService) forget() {
	s.mu.Lock()
	s.cached = nil
	s.mu.Unlock()
}

func (s *AIService) load(ctx context.Context) (AISettings, error) {
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return AISettings{}, err
	}
	vals := map[string]string{}
	for _, r := range rows {
		if strings.HasPrefix(r.Key, "ai.") {
			vals[r.Key] = r.Value
		}
	}
	st := AISettings{
		Enabled:     vals[aiKeyEnabled] == "true",
		Format:      vals[aiKeyFormat],
		BaseURL:     vals[aiKeyBaseURL],
		Model:       vals[aiKeyModel],
		Vision:      vals[aiKeyVision] == "true",
		Concurrency: atoiOr(vals[aiKeyConcurrency], AIDefaultConcurrency),
		TimeoutSec:  atoiOr(vals[aiKeyTimeout], AIDefaultTimeoutSec),
		ServerKey:   s.box != nil,
	}
	if st.Format == "" {
		st.Format = ai.FormatAnthropic
	}
	if st.Format == ai.FormatAnthropic {
		if st.BaseURL == "" {
			st.BaseURL = ai.DefaultAnthropicURL
		}
		if st.Model == "" {
			st.Model = ai.DefaultAnthropicModel
		}
	}
	if sealed := vals[aiKeyAPIKey]; sealed != "" {
		st.HasKey = true
		switch {
		case s.box == nil:
			st.KeyError = "Kunci server belum ada. Isi APP_KEY, lalu masukkan ulang kunci API."
		default:
			plain, err := s.box.Open(sealed, aiKeyAPIKey)
			if err != nil {
				st.KeyError = "Kunci API tersimpan tidak bisa dibuka dengan kunci server ini. Masukkan ulang kunci API."
			} else {
				st.apiKey = plain
			}
		}
	}
	if h := vals[aiKeyHalt]; h != "" {
		var halt AIHalt
		if json.Unmarshal([]byte(h), &halt) == nil && halt.Reason != "" {
			st.Halt = &halt
		}
	}
	return st, nil
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return def
}

// resolve memeriksa isian form dan menggabungkannya dengan kunci tersimpan.
func (s *AIService) resolve(ctx context.Context, in AISettingsInput) (AISettings, error) {
	cur, err := s.load(ctx)
	if err != nil {
		return AISettings{}, err
	}
	st := AISettings{Enabled: in.Enabled, Vision: in.Vision, ServerKey: s.box != nil, Halt: cur.Halt}
	st.Format = strings.TrimSpace(in.Format)
	if st.Format != ai.FormatAnthropic && st.Format != ai.FormatOpenAI {
		return st, aiInvalid("pilih format API")
	}
	st.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	st.Model = strings.TrimSpace(in.Model)
	if st.Format == ai.FormatAnthropic {
		if st.BaseURL == "" {
			st.BaseURL = ai.DefaultAnthropicURL
		}
		if st.Model == "" {
			st.Model = ai.DefaultAnthropicModel
		}
	}
	if st.BaseURL == "" {
		return st, aiInvalid("alamat API wajib diisi")
	}
	if len(st.BaseURL) > 500 {
		return st, aiInvalid("alamat API terlalu panjang")
	}
	if _, err := ai.ValidateBaseURL(st.BaseURL); err != nil {
		return st, aiInvalid("%s", err.Error())
	}
	if st.Model == "" {
		return st, aiInvalid("model wajib diisi")
	}
	if len(st.Model) > 200 {
		return st, aiInvalid("nama model terlalu panjang")
	}
	st.Concurrency = in.Concurrency
	if st.Concurrency == 0 {
		st.Concurrency = AIDefaultConcurrency
	}
	if st.Concurrency < 1 || st.Concurrency > AIMaxConcurrency {
		return st, aiInvalid("permintaan bersamaan harus 1 sampai %d", AIMaxConcurrency)
	}
	st.TimeoutSec = in.TimeoutSec
	if st.TimeoutSec == 0 {
		st.TimeoutSec = AIDefaultTimeoutSec
	}
	if st.TimeoutSec < AIMinTimeoutSec || st.TimeoutSec > AIMaxTimeoutSec {
		return st, aiInvalid("batas waktu harus %d sampai %d detik", AIMinTimeoutSec, AIMaxTimeoutSec)
	}
	if in.APIKey == nil {
		st.HasKey, st.KeyError, st.apiKey = cur.HasKey, cur.KeyError, cur.apiKey
	} else {
		k := strings.TrimSpace(*in.APIKey)
		if len(k) > 1000 {
			return st, aiInvalid("kunci API terlalu panjang")
		}
		if k != "" && s.box == nil {
			return st, fmt.Errorf("%w: %w", ErrAIInvalid, secretbox.ErrNoKey)
		}
		st.HasKey, st.apiKey = k != "", k
	}
	return st, nil
}

// SaveSettings menyimpan pengaturan. Bila Koreksi AI dinyalakan, uji singkat
// dijalankan lebih dulu dan pengaturan hanya disimpan bila uji berhasil;
// antrean yang berhenti ikut dijalankan lagi.
func (s *AIService) SaveSettings(ctx context.Context, in AISettingsInput, by uuid.UUID) (AISettings, *ai.Result, error) {
	st, err := s.resolve(ctx, in)
	if err != nil {
		return AISettings{}, nil, err
	}
	var res *ai.Result
	if st.Enabled {
		if st.KeyError != "" {
			return AISettings{}, nil, aiInvalid("%s", st.KeyError)
		}
		if st.Format == ai.FormatAnthropic && st.BaseURL == ai.DefaultAnthropicURL && !st.HasKey {
			return AISettings{}, nil, aiInvalid("kunci API wajib diisi untuk %s", ai.DefaultAnthropicURL)
		}
		r, err := s.testWith(ctx, st, AISample)
		if err != nil {
			return AISettings{}, nil, fmt.Errorf("%w: %w", ErrAITest, err)
		}
		res = &r
		st.Halt = nil
	}
	values := map[string]string{
		aiKeyEnabled:     strconv.FormatBool(st.Enabled),
		aiKeyFormat:      st.Format,
		aiKeyBaseURL:     st.BaseURL,
		aiKeyModel:       st.Model,
		aiKeyVision:      strconv.FormatBool(st.Vision),
		aiKeyConcurrency: strconv.Itoa(st.Concurrency),
		aiKeyTimeout:     strconv.Itoa(st.TimeoutSec),
	}
	if in.APIKey != nil {
		values[aiKeyAPIKey] = ""
		if st.apiKey != "" {
			sealed, err := s.box.Seal(st.apiKey, aiKeyAPIKey)
			if err != nil {
				return AISettings{}, nil, err
			}
			values[aiKeyAPIKey] = sealed
			st.KeyError = ""
		}
	}
	if st.Enabled {
		values[aiKeyHalt] = ""
	}
	var uid pgtype.UUID
	if by != uuid.Nil {
		uid = pgtype.UUID{Bytes: by, Valid: true}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AISettings{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	for k, v := range values {
		if err := q.UpsertSetting(ctx, gen.UpsertSettingParams{Key: k, Value: v, UpdatedBy: uid}); err != nil {
			return AISettings{}, nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AISettings{}, nil, err
	}
	s.forget()
	return st, res, nil
}

// Test menilai satu contoh jawaban dengan isian form (belum disimpan). Tidak
// ada yang disimpan.
func (s *AIService) Test(ctx context.Context, in AISettingsInput, req ai.Request) (ai.Result, error) {
	st, err := s.resolve(ctx, in)
	if err != nil {
		return ai.Result{}, err
	}
	if in.APIKey == nil && st.KeyError != "" {
		return ai.Result{}, aiInvalid("%s", st.KeyError)
	}
	return s.testWith(ctx, st, req)
}

func (s *AIService) testWith(ctx context.Context, st AISettings, req ai.Request) (ai.Result, error) {
	g, err := ai.New(st.config(), s.hc)
	if err != nil {
		return ai.Result{}, aiInvalid("%s", err.Error())
	}
	return g.Grade(ctx, req)
}

// graderFor mengembalikan Grader untuk pengaturan st. Grader dipakai ulang
// selama pengaturannya sama (format Kompatibel OpenAI mengingat bentuk
// keluaran yang diterima penyedia).
func (s *AIService) graderFor(st AISettings) (ai.Grader, error) {
	cfg := st.config()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.grader != nil && s.graderKey == cfg {
		return s.grader, nil
	}
	g, err := ai.New(cfg, s.hc)
	if err != nil {
		return nil, err
	}
	s.grader, s.graderKey = g, cfg
	return g, nil
}

// Halt menghentikan antrean sampai admin menekan Lanjutkan atau menyimpan
// pengaturan yang lolos uji.
func (s *AIService) Halt(ctx context.Context, reason string) error {
	raw, err := json.Marshal(AIHalt{Reason: reason, At: time.Now()})
	if err != nil {
		return err
	}
	err = s.q.UpsertSetting(ctx, gen.UpsertSettingParams{Key: aiKeyHalt, Value: string(raw)})
	s.forget()
	return err
}

// Resume menjalankan lagi antrean yang berhenti.
func (s *AIService) Resume(ctx context.Context, by uuid.UUID) error {
	var uid pgtype.UUID
	if by != uuid.Nil {
		uid = pgtype.UUID{Bytes: by, Valid: true}
	}
	err := s.q.UpsertSetting(ctx, gen.UpsertSettingParams{Key: aiKeyHalt, Value: "", UpdatedBy: uid})
	s.forget()
	return err
}

// AIUsage adalah ringkasan pemakaian Koreksi AI.
type AIUsage struct {
	Days         int   `json:"days"`
	Graded       int64 `json:"graded"`
	Failed       int64 `json:"failed"`
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	Open         int64 `json:"open"`
}

// Usage merangkum pemakaian 30 hari terakhir dan isi antrean saat ini.
func (s *AIService) Usage(ctx context.Context) (AIUsage, error) {
	const days = 30
	row, err := s.q.AIUsageSince(ctx, time.Now().AddDate(0, 0, -days))
	if err != nil {
		return AIUsage{}, err
	}
	open, err := s.q.CountOpenAIJobsAll(ctx)
	if err != nil {
		return AIUsage{}, err
	}
	return AIUsage{
		Days: days, Graded: row.Graded, Failed: row.Failed,
		InputTokens: row.InputTokens, OutputTokens: row.OutputTokens, Open: open,
	}, nil
}

// AIEnqueueResult merangkum jawaban yang dimasukkan ke antrean.
type AIEnqueueResult struct {
	Queued int `json:"queued"`
	// Teacher adalah jawaban manual yang tetap dikoreksi guru: soalnya tanpa
	// jawaban rujukan maupun pedoman, atau ada gambar sedangkan model tidak
	// membaca gambar.
	Teacher int `json:"teacher"`
}

func (r *AIEnqueueResult) add(o AIEnqueueResult) {
	r.Queued += o.Queued
	r.Teacher += o.Teacher
}

// aiCandidate adalah jawaban manual yang belum dinilai.
type aiCandidate struct {
	QuestionID uuid.UUID
	OK         bool
}

// Enqueue memasukkan jawaban manual attempt yang belum dinilai ke antrean.
// Tanpa force hanya untuk jadwal yang memakai Koreksi AI (dipanggil saat
// siswa selesai); force dipakai menu Koreksi dengan AI. Aman dipanggil
// berulang: pekerjaan yang sudah ada tidak dibuat lagi.
func (s *AIService) Enqueue(ctx context.Context, attemptID uuid.UUID, force bool) (AIEnqueueResult, error) {
	return s.enqueue(ctx, attemptID, force, nil)
}

// enqueue seperti Enqueue. manual berisi jawaban manual yang belum dinilai
// bila pemanggil sudah membacanya; nil berarti dibaca di sini.
func (s *AIService) enqueue(ctx context.Context, attemptID uuid.UUID, force bool, manual map[uuid.UUID]json.RawMessage) (AIEnqueueResult, error) {
	var res AIEnqueueResult
	st, err := s.Settings(ctx)
	if err != nil || !st.Enabled {
		return res, err
	}
	att, err := s.q.GetAttemptForAI(ctx, attemptID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res, nil
		}
		return res, err
	}
	if (!force && !att.AiGrading) || !aiAttemptDone(att.Status) {
		return res, nil
	}
	if manual == nil {
		if manual, err = s.unreviewed(ctx, attemptID); err != nil {
			return res, err
		}
	}
	items, err := s.candidates(ctx, manual, st.Vision)
	if err != nil {
		return res, err
	}
	priority := AIPriorityNormal
	if att.RetakeEnabled {
		priority = AIPriorityRetake
	}
	for _, it := range items {
		if !it.OK {
			res.Teacher++
			continue
		}
		n, err := s.q.InsertAIJob(ctx, gen.InsertAIJobParams{
			AttemptID: attemptID, QuestionID: it.QuestionID, TryNo: att.TryNo, Priority: priority,
		})
		if err != nil {
			return res, err
		}
		res.Queued += int(n)
	}
	return res, nil
}

func aiAttemptDone(status string) bool { return status == "submitted" || status == "graded" }

// unreviewed mengembalikan jawaban attempt yang belum dinilai (oleh guru
// maupun AI), termasuk jawaban soal otomatis.
func (s *AIService) unreviewed(ctx context.Context, attemptID uuid.UUID) (map[uuid.UUID]json.RawMessage, error) {
	answers, err := s.exams.ListAnswers(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	if len(answers) == 0 {
		return nil, nil
	}
	reviews, err := s.q.ListEssayReviews(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	reviewed := make(map[uuid.UUID]bool, len(reviews))
	for _, r := range reviews {
		reviewed[r.QuestionID] = true
	}
	byID := make(map[uuid.UUID]json.RawMessage, len(answers))
	for _, a := range answers {
		if !reviewed[a.QuestionID] {
			byID[a.QuestionID] = a.Answer
		}
	}
	return byID, nil
}

// candidates memilih jawaban soal manual yang terisi.
func (s *AIService) candidates(ctx context.Context, byID map[uuid.UUID]json.RawMessage, vision bool) ([]aiCandidate, error) {
	if len(byID) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	rows, err := s.q.ListQuestionsForAI(ctx, ids)
	if err != nil {
		return nil, err
	}
	var out []aiCandidate
	for _, r := range rows {
		if !question.Type(r.QuestionType).IsManual() {
			continue
		}
		ans, err := question.DecodeAnswer(byID[r.ID])
		if err != nil || manualBlank(ans) {
			continue
		}
		var p question.Payload
		var k question.AnswerKey
		_ = json.Unmarshal(r.Payload, &p)
		_ = json.Unmarshal(r.AnswerKey, &k)
		ok, _ := aiGradable(p, k, ans, vision)
		out = append(out, aiCandidate{QuestionID: r.ID, OK: ok})
	}
	return out, nil
}

// aiGradable melaporkan apakah jawaban manual bisa dinilai AI, dan bila
// tidak, alasannya (jawaban diserahkan ke guru).
func aiGradable(p question.Payload, k question.AnswerKey, ans question.Answer, vision bool) (bool, string) {
	if !hasGuide(k) {
		return false, "soal belum punya jawaban rujukan atau pedoman penilaian"
	}
	if !vision && (len(ans.Images) > 0 || payloadHasImage(p)) {
		return false, "ada gambar, sedangkan model diatur tidak membaca gambar"
	}
	return true, ""
}

func hasGuide(k question.AnswerKey) bool {
	return strings.TrimSpace(k.Reference) != "" || strings.TrimSpace(k.Rubric) != ""
}

func payloadHasImage(p question.Payload) bool {
	if p.MediaID != "" || strings.Contains(strings.ToLower(p.Text), "<img") {
		return true
	}
	for _, st := range p.Statements {
		if strings.Contains(strings.ToLower(st.Text), "<img") {
			return true
		}
	}
	return false
}

// EnqueueSchedule memasukkan semua jawaban manual yang belum dinilai di satu
// jadwal ke antrean (menu Koreksi dengan AI). Pekerjaan yang gagal atau
// dilewati untuk percobaan berjalan ikut dimasukkan lagi.
func (s *AIService) EnqueueSchedule(ctx context.Context, scheduleID uuid.UUID) (AIEnqueueResult, error) {
	var res AIEnqueueResult
	st, err := s.Settings(ctx)
	if err != nil {
		return res, err
	}
	if !st.Enabled {
		return res, ErrAIDisabled
	}
	ids, err := s.q.ListAIScheduleAttempts(ctx, scheduleID)
	if err != nil {
		return res, err
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		n, err := s.q.RequeueAttemptAIJobs(ctx, id)
		if err != nil {
			return res, err
		}
		r, err := s.Enqueue(ctx, id, true)
		if err != nil {
			return res, err
		}
		r.Queued += int(n)
		res.add(r)
	}
	return res, nil
}

// RetryFailed memasukkan lagi pekerjaan yang gagal di satu jadwal.
func (s *AIService) RetryFailed(ctx context.Context, scheduleID uuid.UUID) (int64, error) {
	st, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	if !st.Enabled {
		return 0, ErrAIDisabled
	}
	return s.q.RequeueFailedAIJobs(ctx, scheduleID)
}

// AIScheduleJobs adalah ringkasan pekerjaan AI satu jadwal.
type AIScheduleJobs struct {
	Open   int64 `json:"open"`
	Done   int64 `json:"done"`
	Failed int64 `json:"failed"`
}

// ScheduleJobs merangkum pekerjaan AI percobaan berjalan di satu jadwal.
func (s *AIService) ScheduleJobs(ctx context.Context, scheduleID uuid.UUID) (AIScheduleJobs, error) {
	r, err := s.q.CountScheduleAIJobs(ctx, scheduleID)
	if err != nil {
		return AIScheduleJobs{}, err
	}
	return AIScheduleJobs{Open: r.Open, Done: r.Done, Failed: r.Failed}, nil
}

// Progress melaporkan sampai mana penilaian percobaan berjalan: aiOpen bila
// masih ada pekerjaan AI terbuka, waiting bila nilainya belum dihitung.
func (s *AIService) Progress(ctx context.Context, attemptID uuid.UUID) (aiOpen, waiting bool, err error) {
	p, err := s.q.GetGradingProgress(ctx, attemptID)
	return p.AiOpen, p.Waiting, err
}

// Boost mendahulukan pekerjaan attempt yang siswanya menunggu nilai.
func (s *AIService) Boost(ctx context.Context, attemptID uuid.UUID) error {
	return s.q.BoostAIJobs(ctx, gen.BoostAIJobsParams{AttemptID: attemptID, Priority: AIPriorityWaiting})
}

// AIQuestionSummary merangkum soal manual bank jadwal untuk form jadwal.
type AIQuestionSummary struct {
	Manual int64 `json:"manual"`
	// WithoutGuide adalah soal tanpa jawaban rujukan maupun pedoman (tetap
	// dikoreksi guru).
	WithoutGuide int64 `json:"without_guide"`
	// WithImage adalah soal bergambar (butuh model yang membaca gambar).
	WithImage int64 `json:"with_image"`
}

// QuestionSummary menghitung soal manual di bank-bank jadwal.
func (s *AIService) QuestionSummary(ctx context.Context, bankIDs []uuid.UUID) (AIQuestionSummary, error) {
	if len(bankIDs) == 0 {
		return AIQuestionSummary{}, nil
	}
	r, err := s.q.CountManualQuestionsWithoutGuide(ctx, gen.CountManualQuestionsWithoutGuideParams{BankIds: bankIDs, Types: essayTypes})
	if err != nil {
		return AIQuestionSummary{}, err
	}
	return AIQuestionSummary{Manual: r.Total, WithoutGuide: r.WithoutGuide, WithImage: r.WithImage}, nil
}

// AIJob adalah pekerjaan yang sudah diambil worker.
type AIJob = gen.ClaimAIJobsRow

// Claim mengambil sampai n pekerjaan siap jalan (aman untuk beberapa worker).
func (s *AIService) Claim(ctx context.Context, n int) ([]AIJob, error) {
	if _, err := s.q.RequeueStaleAIJobs(ctx); err != nil {
		return nil, err
	}
	return s.q.ClaimAIJobs(ctx, int32(min(max(n, 1), AIMaxConcurrency))) //nolint:gosec // dibatasi 1..AIMaxConcurrency
}

// AIOutcome adalah hasil satu pekerjaan.
type AIOutcome int

// Hasil pekerjaan.
const (
	AIDone AIOutcome = iota + 1
	AIRetry
	AIFailed
	AISkipped
	// AIHalted: antrean berhenti (pekerjaan dikembalikan ke antrean).
	AIHalted
)

// Run menilai satu pekerjaan yang sudah diambil lewat Claim lalu mencatat
// hasilnya. Kesalahan tetap dari penyedia (kunci ditolak, model tidak ada)
// menghentikan seluruh antrean.
func (s *AIService) Run(ctx context.Context, job AIJob) (AIOutcome, error) {
	st, err := s.Settings(ctx)
	if err != nil {
		return s.retry(ctx, job, time.Minute, "pengaturan tidak terbaca")
	}
	if !st.Enabled || st.Halt != nil {
		return AIHalted, s.q.ReleaseAIJob(ctx, job.ID)
	}
	req, skip, err := s.buildRequest(ctx, job, st.Vision)
	if skip != "" {
		return AISkipped, s.finish(ctx, job, "skipped", skip)
	}
	if err != nil {
		if ctx.Err() != nil {
			return AIHalted, s.q.ReleaseAIJob(context.WithoutCancel(ctx), job.ID)
		}
		return AIFailed, s.finish(ctx, job, "failed", err.Error())
	}
	g, err := s.graderFor(st)
	if err != nil {
		if herr := s.Halt(ctx, err.Error()); herr != nil {
			return AIHalted, herr
		}
		return AIHalted, s.q.ReleaseAIJob(ctx, job.ID)
	}
	res, err := g.Grade(ctx, req)
	if err != nil {
		return s.onError(ctx, job, err)
	}
	s.permStreak("")
	return s.save(ctx, job, res)
}

// onError mencatat kesalahan penilaian sesuai golongannya.
func (s *AIService) onError(ctx context.Context, job AIJob, err error) (AIOutcome, error) {
	if ctx.Err() != nil {
		// Worker berhenti: pekerjaan dikembalikan tanpa dihitung.
		return AIHalted, s.q.ReleaseAIJob(context.WithoutCancel(ctx), job.ID)
	}
	msg := err.Error()
	switch ai.KindOf(err) {
	case ai.KindPermanent:
		var e *ai.Error
		if errors.As(err, &e) && haltStatus(e.Status) {
			if herr := s.Halt(ctx, msg); herr != nil {
				return AIHalted, herr
			}
			return AIHalted, s.q.ReleaseAIJob(ctx, job.ID)
		}
		if s.permStreak(msg) >= aiPermHaltRun {
			if herr := s.Halt(ctx, msg); herr != nil {
				return AIHalted, herr
			}
		}
		return AIFailed, s.finish(ctx, job, "failed", msg)
	case ai.KindRefused:
		return AIFailed, s.finish(ctx, job, "failed", msg)
	case ai.KindBadOutput:
		if job.Tries >= 2 {
			return AIFailed, s.finish(ctx, job, "failed", msg)
		}
		return s.retry(ctx, job, 0, msg)
	default:
		if int(job.Tries) > len(aiRetryGaps) {
			return AIFailed, s.finish(ctx, job, "failed", msg)
		}
		return s.retry(ctx, job, aiRetryGaps[max(job.Tries-1, 0)], msg)
	}
}

// haltStatus: kesalahan yang pasti berulang untuk semua jawaban (kunci
// ditolak, tagihan, akses, model atau alamat salah).
func haltStatus(status int) bool {
	return status == 401 || status == 402 || status == 403 || status == 404
}

// permStreak mencatat satu kesalahan tetap dan mengembalikan berapa kali
// pesan yang sama muncul berturut-turut. Pesan kosong mengosongkan hitungan.
func (s *AIService) permStreak(msg string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case msg == "":
		s.permMsg, s.permRun = "", 0
	case msg == s.permMsg:
		s.permRun++
	default:
		s.permMsg, s.permRun = msg, 1
	}
	return s.permRun
}

func (s *AIService) retry(ctx context.Context, job AIJob, gap time.Duration, msg string) (AIOutcome, error) {
	return AIRetry, s.q.RetryAIJob(ctx, gen.RetryAIJobParams{ID: job.ID, NextRunAt: time.Now().Add(gap), LastError: cutText(msg, 500)})
}

// finish menutup pekerjaan yang tidak menghasilkan nilai (gagal atau dilewati).
func (s *AIService) finish(ctx context.Context, job AIJob, status, msg string) error {
	return s.q.FinishAIJob(ctx, gen.FinishAIJobParams{ID: job.ID, Status: status, LastError: cutText(msg, 500)})
}

func cutText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// save menyimpan nilai AI di bawah kunci attempt lalu menghitung ulang nilai
// attempt. Nilai tidak disimpan bila guru sudah menilai atau attempt sudah
// berubah (di-reset atau diulang) sejak pekerjaan dibuat.
func (s *AIService) save(ctx context.Context, job AIJob, res ai.Result) (AIOutcome, error) {
	outcome := AIDone
	err := s.exams.WithAttemptLock(ctx, job.AttemptID, func(ex *ExamService, q *gen.Queries) error {
		att, err := q.GetAttemptForAI(ctx, job.AttemptID)
		if err != nil || att.TryNo != job.TryNo || !aiAttemptDone(att.Status) {
			outcome = AISkipped
			return q.FinishAIJob(ctx, gen.FinishAIJobParams{
				ID: job.ID, Status: "skipped", LastError: "attempt di-reset atau diulang", Model: res.Model,
				InputTokens: res.InputTokens, OutputTokens: res.OutputTokens,
			})
		}
		n, err := q.UpsertAIReview(ctx, gen.UpsertAIReviewParams{
			AttemptID: job.AttemptID, QuestionID: job.QuestionID,
			Score: numericFromFloat(float64(res.Score)), Note: res.Reason,
			AiFlag: res.Flag, AiModel: res.Model,
		})
		if err != nil {
			return err
		}
		status, msg := "done", ""
		if n == 0 {
			outcome, status, msg = AISkipped, "skipped", "sudah dinilai guru"
		}
		if err := q.FinishAIJob(ctx, gen.FinishAIJobParams{
			ID: job.ID, Status: status, LastError: msg, Model: res.Model,
			InputTokens: res.InputTokens, OutputTokens: res.OutputTokens,
		}); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if _, _, err := ex.Grade(ctx, job.AttemptID); err != nil && !errors.Is(err, ErrNotSubmitted) {
			return err
		}
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return AIHalted, s.q.ReleaseAIJob(context.WithoutCancel(ctx), job.ID)
		}
		return s.retry(ctx, job, time.Minute, "nilai AI gagal disimpan: "+err.Error())
	}
	s.exams.changed(job.AttemptID)
	return outcome, nil
}

// buildRequest menyusun permintaan penilaian. skip berisi alasan bila
// pekerjaan tidak perlu dijalankan (jawaban diserahkan ke guru atau sudah
// tidak relevan).
func (s *AIService) buildRequest(ctx context.Context, job AIJob, vision bool) (ai.Request, string, error) {
	att, err := s.q.GetAttemptForAI(ctx, job.AttemptID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ai.Request{}, "attempt sudah tidak ada", nil
		}
		return ai.Request{}, "", err
	}
	if att.TryNo != job.TryNo || !aiAttemptDone(att.Status) {
		return ai.Request{}, "attempt di-reset atau diulang", nil
	}
	if done, err := s.q.HasTeacherReview(ctx, gen.HasTeacherReviewParams{AttemptID: job.AttemptID, QuestionID: job.QuestionID}); err != nil {
		return ai.Request{}, "", err
	} else if done {
		return ai.Request{}, "sudah dinilai guru", nil
	}
	row, err := s.q.GetQuestion(ctx, job.QuestionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ai.Request{}, "soal sudah dihapus", nil
		}
		return ai.Request{}, "", err
	}
	if !question.Type(row.QuestionType).IsManual() {
		return ai.Request{}, "bukan soal uraian", nil
	}
	var p question.Payload
	var k question.AnswerKey
	if err := json.Unmarshal(row.Payload, &p); err != nil {
		return ai.Request{}, "", errors.New("data soal rusak")
	}
	if len(row.AnswerKey) > 0 {
		if err := json.Unmarshal(row.AnswerKey, &k); err != nil {
			return ai.Request{}, "", errors.New("kunci soal rusak")
		}
	}
	answers, err := s.exams.ListAnswers(ctx, job.AttemptID)
	if err != nil {
		return ai.Request{}, "", err
	}
	var raw json.RawMessage
	for _, a := range answers {
		if a.QuestionID == job.QuestionID {
			raw = a.Answer
			break
		}
	}
	ans, err := question.DecodeAnswer(raw)
	if err != nil || manualBlank(ans) {
		return ai.Request{}, "jawaban kosong", nil
	}
	if ok, why := aiGradable(p, k, ans, vision); !ok {
		return ai.Request{}, why, nil
	}
	text, refs := richtext.PlainText(p.Text)
	if p.MediaID != "" {
		refs = append([]richtext.ImageRef{{MediaID: p.MediaID}}, refs...)
	}
	req := ai.Request{Question: text, Reference: k.Reference, Rubric: k.Rubric, Answer: ans.Text}
	for _, st := range p.Statements {
		t, more := richtext.PlainTextFrom(st.Text, len(refs))
		req.Statements = append(req.Statements, t)
		refs = append(refs, more...)
	}
	if !vision {
		return req, "", nil
	}
	for _, id := range ans.Images {
		refs = append(refs, richtext.ImageRef{MediaID: id})
	}
	if len(refs) > aiMaxImages {
		return ai.Request{}, "", fmt.Errorf("gambar soal dan jawaban lebih dari %d", aiMaxImages)
	}
	for i, ref := range refs {
		img, err := s.loadImage(ctx, ref)
		if err != nil {
			if ctx.Err() != nil {
				return ai.Request{}, "", ctx.Err()
			}
			return ai.Request{}, "", err
		}
		req.Images = append(req.Images, img)
		if i < len(refs)-len(ans.Images) {
			req.QuestionImages++
		}
	}
	return req, "", nil
}

// loadImage memuat gambar dari Media atau dari data URI.
func (s *AIService) loadImage(ctx context.Context, ref richtext.ImageRef) (ai.Image, error) {
	if ref.MediaID != "" {
		id, err := uuid.Parse(ref.MediaID)
		if err != nil {
			return ai.Image{}, errors.New("ID gambar tidak valid")
		}
		return s.openMedia(ctx, id)
	}
	if rest, ok := strings.CutPrefix(ref.Src, "data:"); ok {
		meta, data, ok := strings.Cut(rest, ",")
		mime, isB64 := strings.CutSuffix(meta, ";base64")
		mime = strings.ToLower(mime)
		if !ok || !isB64 || !aiImageTypes[mime] {
			return ai.Image{}, errors.New("gambar soal tidak didukung AI")
		}
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return ai.Image{}, errors.New("gambar soal rusak")
		}
		if len(raw) > aiMaxImageSize {
			return ai.Image{}, errors.New("gambar lebih dari 5 MB")
		}
		return ai.Image{MediaType: mime, Data: raw}, nil
	}
	return ai.Image{}, errors.New("gambar dari alamat luar tidak dikirim ke AI")
}

func (s *AIService) openMedia(ctx context.Context, id uuid.UUID) (ai.Image, error) {
	if s.media == nil {
		return ai.Image{}, errors.New("penyimpanan gambar tidak tersedia")
	}
	rc, m, err := s.media.Open(ctx, id)
	if err != nil {
		return ai.Image{}, errors.New("gambar tidak bisa dibuka")
	}
	defer func() { _ = rc.Close() }()
	mime := strings.ToLower(m.Mime)
	if !aiImageTypes[mime] {
		return ai.Image{}, fmt.Errorf("jenis gambar %s tidak didukung AI", m.Mime)
	}
	data, err := io.ReadAll(io.LimitReader(rc, aiMaxImageSize+1))
	if err != nil {
		return ai.Image{}, errors.New("gambar tidak bisa dibaca")
	}
	if len(data) > aiMaxImageSize {
		return ai.Image{}, errors.New("gambar lebih dari 5 MB")
	}
	return ai.Image{MediaType: mime, Data: data}, nil
}
