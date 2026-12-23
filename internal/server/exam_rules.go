package server

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// transitionKey menyimpan waktu attempt masuk layar transisi antar part.
func transitionKey(attemptID string) string { return "exam:transition:" + attemptID }

// answerFilled menilai apakah jawaban tersimpan berisi isian. Logika sama
// dengan answered() di exam.js.
func answerFilled(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var a map[string]any
	if err := json.Unmarshal(raw, &a); err != nil || a == nil {
		return false
	}
	if v, ok := a["choice"]; ok && truthy(v) {
		return true
	}
	if s, ok := a["text"].(string); ok && strings.TrimSpace(s) != "" {
		return true
	}
	// images: esai yang hanya dijawab dengan foto tetap dianggap terjawab.
	for _, k := range []string{"choices", "pairs", "order", "cells", "groups", "blanks", "labels", "images"} {
		arr, _ := a[k].([]any)
		for _, x := range arr {
			switch v := x.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					return true
				}
			case map[string]any:
				if r, ok := v["right"]; ok && truthy(r) {
					return true
				}
				if len(v) > 0 {
					return true
				}
			default:
				if truthy(v) {
					return true
				}
			}
		}
	}
	if arr, ok := a["booleans"].([]any); ok {
		for _, x := range arr {
			if _, isBool := x.(bool); isBool {
				return true
			}
		}
	}
	if arr, ok := a["checks"].([]any); ok {
		for _, x := range arr {
			if truthy(x) {
				return true
			}
		}
	}
	return false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	default:
		return true
	}
}

// unansweredInPart menghitung soal kosong pada part attempt.
func (a *App) unansweredInPart(c *fiber.Ctx, scheduleID, attemptID uuid.UUID, part int32) (int, error) {
	paket, err := a.exams.GetPaket(c.UserContext(), scheduleID, paketTTL)
	if err != nil {
		return 0, err
	}
	answers, err := a.exams.ListAnswers(c.UserContext(), attemptID)
	if err != nil {
		return 0, err
	}
	filled := map[string]bool{}
	for _, an := range answers {
		if answerFilled(an.Answer) {
			filled[an.QuestionID.String()] = true
		}
	}
	empty := 0
	for _, p := range paket.Parts {
		if int64(p.Index) != int64(part) {
			continue
		}
		for _, q := range p.Questions {
			if !filled[q.ID] {
				empty++
			}
		}
	}
	return empty, nil
}

// transitionLeft mengembalikan sisa detik jeda transisi part.
func (a *App) transitionLeft(c *fiber.Ctx, attemptID string, transitionSec int32) int64 {
	if transitionSec <= 0 {
		return 0
	}
	ms, err := a.rdb.Get(c.UserContext(), transitionKey(attemptID)).Int64()
	if err != nil {
		return 0
	}
	left := time.Until(time.UnixMilli(ms).Add(time.Duration(transitionSec) * time.Second))
	if left <= 0 {
		return 0
	}
	return int64(left.Seconds() + 0.999)
}

// submitOpenAt mengembalikan saat ujian boleh dikumpulkan (mulai + waktu
// minimal), atau nil bila tidak ada waktu minimal atau ujian belum dimulai.
func submitOpenAt(startedAt *time.Time, minSubmitMin int32) *time.Time {
	if startedAt == nil || minSubmitMin <= 0 {
		return nil
	}
	t := startedAt.Add(time.Duration(minSubmitMin) * time.Minute)
	return &t
}

// minTimeMessage menulis jam ujian boleh dikumpulkan (zona aplikasi, TZ)
// dan sisa menitnya, dibulatkan ke atas.
func minTimeMessage(openAt, now time.Time) string {
	mins := int(math.Ceil(openAt.Sub(now).Minutes()))
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("Ujian baru bisa dikumpulkan pukul %s (%d menit lagi).",
		openAt.In(time.Local).Format("15.04"), mins)
}

// finishText adalah teks halaman selesai ujian: setelan admin
// exam.finish_text, atau teks bawaan dari env bila kosong.
func (a *App) finishText(c *fiber.Ctx) string {
	if a.settings != nil {
		if v, err := a.settings.Recent(c.UserContext(), "exam.finish_text"); err == nil && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return a.cfg.Exam.FinishText
}
