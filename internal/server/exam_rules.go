package server

import (
	"encoding/json"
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
	for _, k := range []string{"choices", "pairs", "order", "cells", "groups", "blanks", "labels"} {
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
