package server

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/ai"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerAIRoutes mendaftarkan rute Koreksi AI. Pengaturan penyedia hanya
// untuk izin setting.ai; memasukkan jadwal ke antrean memakai izin koreksi.
func (a *App) registerAIRoutes(admin fiber.Router) {
	admin.Get("/ai/data", a.requirePerm("setting.ai"), a.handleAIData)
	admin.Post("/ai/save", a.requirePerm("setting.ai"), a.handleAISave)
	admin.Post("/ai/test", a.requirePerm("setting.ai"), a.handleAITest)
	admin.Post("/ai/resume", a.requirePerm("setting.ai"), a.handleAIResume)
	admin.Get("/ai/usage", a.requirePerm("setting.ai"), a.handleAIUsage)
	admin.Get("/koreksi/ai", a.requirePerm("koreksi.view"), a.handleCorrectionAIState)
	admin.Post("/koreksi/ai", a.requirePerm("koreksi.save"), a.handleCorrectionAIQueue)
}

// handleAIData mengembalikan pengaturan Koreksi AI (tanpa kunci API),
// ringkasan pemakaian, dan contoh untuk modal Uji koreksi.
func (a *App) handleAIData(c *fiber.Ctx) error {
	ctx := c.UserContext()
	st, err := a.ai.Settings(ctx)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat pengaturan Koreksi AI")
	}
	usage, err := a.ai.Usage(ctx)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat pemakaian Koreksi AI")
	}
	return apiOK(c, fiber.Map{
		"settings": st,
		"usage":    usage,
		"sample": fiber.Map{
			"question":  service.AISample.Question,
			"reference": service.AISample.Reference,
			"rubric":    service.AISample.Rubric,
			"answer":    service.AISample.Answer,
		},
		"defaults": fiber.Map{
			"anthropic_url":   ai.DefaultAnthropicURL,
			"anthropic_model": ai.DefaultAnthropicModel,
			"concurrency":     service.AIDefaultConcurrency,
			"max_concurrency": service.AIMaxConcurrency,
			"timeout_sec":     service.AIDefaultTimeoutSec,
			"min_timeout_sec": service.AIMinTimeoutSec,
			"max_timeout_sec": service.AIMaxTimeoutSec,
		},
	})
}

// aiInput membaca isian form Koreksi AI. Kunci API hanya diubah bila
// api_key_action bernilai "set" (diisi) atau "clear" (dihapus).
func aiInput(c *fiber.Ctx) service.AISettingsInput {
	in := service.AISettingsInput{
		Enabled: c.FormValue("enabled") == "true",
		Format:  c.FormValue("format"),
		BaseURL: c.FormValue("base_url"),
		Model:   c.FormValue("model"),
		Vision:  c.FormValue("vision") == "true",
	}
	in.Concurrency, _ = strconv.Atoi(strings.TrimSpace(c.FormValue("concurrency")))
	in.TimeoutSec, _ = strconv.Atoi(strings.TrimSpace(c.FormValue("timeout_sec")))
	switch c.FormValue("api_key_action") {
	case "set":
		k := c.FormValue("api_key")
		in.APIKey = &k
	case "clear":
		k := ""
		in.APIKey = &k
	}
	return in
}

// aiErrMessage mengubah kesalahan Koreksi AI menjadi pesan untuk admin.
func aiErrMessage(err error) (int, string) {
	var e *ai.Error
	switch {
	case errors.As(err, &e):
		return fiber.StatusBadGateway, "Uji koreksi gagal: " + e.Error()
	case errors.Is(err, service.ErrAIInvalid), errors.Is(err, service.ErrAITest):
		msg := err.Error()
		msg = strings.TrimPrefix(msg, service.ErrAIInvalid.Error()+": ")
		return fiber.StatusBadRequest, upperFirst(msg)
	default:
		return fiber.StatusInternalServerError, "Gagal memproses Koreksi AI"
	}
}

// handleAISave menyimpan pengaturan. Bila Koreksi AI dinyalakan, uji singkat
// dijalankan lebih dulu; gagal berarti tidak ada yang disimpan.
func (a *App) handleAISave(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	by, _ := uuid.Parse(sess.UserID)
	in := aiInput(c)
	ctx, cancel := context.WithTimeout(c.UserContext(), time.Duration(service.AIMaxTimeoutSec+10)*time.Second)
	defer cancel()
	st, res, err := a.ai.SaveSettings(ctx, in, by)
	if err != nil {
		code, msg := aiErrMessage(err)
		if code == fiber.StatusInternalServerError {
			a.log.Error("simpan pengaturan Koreksi AI gagal", "err", err)
		}
		return apiErr(c, code, "AI_SETTINGS", msg)
	}
	// Kunci API tidak pernah dicatat; audit hanya mencatat ada perubahan kunci.
	a.audit(c, "setting.ai.save", "", map[string]any{
		"enabled":     st.Enabled,
		"format":      st.Format,
		"base_url":    st.BaseURL,
		"model":       st.Model,
		"vision":      st.Vision,
		"key_changed": in.APIKey != nil,
	})
	return apiOK(c, fiber.Map{"settings": st, "test": aiResultMap(res)})
}

// handleAITest menilai contoh jawaban dengan isian form tanpa menyimpan.
func (a *App) handleAITest(c *fiber.Ctx) error {
	in := aiInput(c)
	req := ai.Request{
		Question:  strings.TrimSpace(c.FormValue("question")),
		Reference: strings.TrimSpace(c.FormValue("reference")),
		Rubric:    strings.TrimSpace(c.FormValue("rubric")),
		Answer:    strings.TrimSpace(c.FormValue("answer")),
	}
	if req.Question == "" || req.Answer == "" {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Soal dan jawaban siswa wajib diisi")
	}
	if req.Reference == "" && req.Rubric == "" {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Isi jawaban rujukan atau pedoman penilaian")
	}
	ctx, cancel := context.WithTimeout(c.UserContext(), time.Duration(service.AIMaxTimeoutSec+10)*time.Second)
	defer cancel()
	res, err := a.ai.Test(ctx, in, req)
	if err != nil {
		code, msg := aiErrMessage(err)
		if code == fiber.StatusInternalServerError {
			a.log.Error("uji Koreksi AI gagal", "err", err)
		}
		return apiErr(c, code, "AI_TEST", msg)
	}
	return apiOK(c, fiber.Map{"test": aiResultMap(&res)})
}

func aiResultMap(r *ai.Result) fiber.Map {
	if r == nil {
		return nil
	}
	return fiber.Map{
		"score":         r.Score,
		"reason":        r.Reason,
		"flag":          r.Flag,
		"model":         r.Model,
		"input_tokens":  r.InputTokens,
		"output_tokens": r.OutputTokens,
		"duration_ms":   r.Duration.Milliseconds(),
	}
}

// handleAIResume menjalankan lagi antrean yang berhenti.
func (a *App) handleAIResume(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	by, _ := uuid.Parse(sess.UserID)
	if err := a.ai.Resume(c.UserContext(), by); err != nil {
		a.log.Error("lanjutkan Koreksi AI gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal melanjutkan antrean")
	}
	a.audit(c, "setting.ai.resume", "", nil)
	return apiOK(c, nil)
}

// handleAIUsage merangkum pemakaian 30 hari terakhir.
func (a *App) handleAIUsage(c *fiber.Ctx) error {
	usage, err := a.ai.Usage(c.UserContext())
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat pemakaian Koreksi AI")
	}
	return apiOK(c, fiber.Map{"usage": usage})
}

// handleCorrectionAIState mengembalikan keadaan Koreksi AI untuk halaman
// Koreksi: aktif atau tidak, antrean berhenti, dan pekerjaan satu jadwal.
func (a *App) handleCorrectionAIState(c *fiber.Ctx) error {
	ctx := c.UserContext()
	st, err := a.ai.Settings(ctx)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat Koreksi AI")
	}
	out := fiber.Map{"enabled": st.Enabled, "halt": st.Halt}
	if st.Halt != nil {
		out["halt_at"] = aiHaltAt(st.Halt.At)
	}
	if raw := c.Query("schedule_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
		}
		if !a.canCorrect(c, id) {
			return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
		}
		jobs, err := a.ai.ScheduleJobs(ctx, id)
		if err != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat antrean Koreksi AI")
		}
		out["jobs"] = jobs
	}
	return apiOK(c, out)
}

// handleCorrectionAIQueue memasukkan jawaban satu jadwal ke antrean AI:
// mode "antre" untuk jawaban yang belum dinilai, "ulangi" untuk yang gagal.
func (a *App) handleCorrectionAIQueue(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.FormValue("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	if !a.canCorrect(c, id) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	ctx := c.UserContext()
	mode := c.FormValue("mode")
	var out fiber.Map
	switch mode {
	case "antre":
		res, err := a.ai.EnqueueSchedule(ctx, id)
		if err != nil {
			return a.aiQueueErr(c, err)
		}
		out = fiber.Map{"queued": res.Queued, "teacher": res.Teacher}
	case "ulangi":
		n, err := a.ai.RetryFailed(ctx, id)
		if err != nil {
			return a.aiQueueErr(c, err)
		}
		out = fiber.Map{"queued": n, "teacher": 0}
	default:
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Pilihan tidak dikenal")
	}
	a.forgetPendingCorrections(c)
	a.audit(c, "koreksi.ai", id.String(), map[string]any{"mode": mode, "queued": out["queued"]})
	return apiOK(c, out)
}

func (a *App) aiQueueErr(c *fiber.Ctx, err error) error {
	if errors.Is(err, service.ErrAIDisabled) {
		return apiErr(c, fiber.StatusConflict, "AI_DISABLED", "Koreksi AI belum diaktifkan di Pengaturan")
	}
	a.log.Error("antre Koreksi AI gagal", "err", err)
	return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memasukkan jawaban ke antrean")
}

// aiView menyusun isi halaman Koreksi AI di Pengaturan.
func (a *App) aiView(c *fiber.Ctx) (*web.AIView, error) {
	ctx := c.UserContext()
	st, err := a.ai.Settings(ctx)
	if err != nil {
		return nil, err
	}
	usage, err := a.ai.Usage(ctx)
	if err != nil {
		return nil, err
	}
	v := &web.AIView{
		Enabled: st.Enabled, Format: st.Format, BaseURL: st.BaseURL, Model: st.Model,
		Vision: st.Vision, Concurrency: st.Concurrency, TimeoutSec: st.TimeoutSec,
		HasKey: st.HasKey, KeyError: st.KeyError, ServerKey: st.ServerKey,
		DefaultURL: ai.DefaultAnthropicURL, DefaultModel: ai.DefaultAnthropicModel,
		MaxConcurrency: service.AIMaxConcurrency, MinTimeout: service.AIMinTimeoutSec, MaxTimeout: service.AIMaxTimeoutSec,
		Sample: web.AISampleView{
			Question: service.AISample.Question, Reference: service.AISample.Reference,
			Rubric: service.AISample.Rubric, Answer: service.AISample.Answer,
		},
		Usage: web.AIUsageView{
			Days: usage.Days, Graded: usage.Graded, Failed: usage.Failed, Open: usage.Open,
			InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		},
	}
	if st.Halt != nil {
		v.HaltReason, v.HaltAt = st.Halt.Reason, aiHaltAt(st.Halt.At)
	}
	return v, nil
}

// aiHaltAt menulis waktu antrean berhenti: jam saja bila hari ini.
func aiHaltAt(t time.Time) string {
	t = t.Local()
	if y, m, d := t.Date(); y == time.Now().Year() && m == time.Now().Month() && d == time.Now().Day() {
		return t.Format("15.04")
	}
	return t.Format("02-01-2006 15.04")
}
