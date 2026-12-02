package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/domain/question"
	"nalar/internal/richtext"
)

// fixQuestionHTML menormalkan teks soal lama yang ter-escape ganda
// (mis. "&lt;p&gt;...") dan menyaring HTML berbahaya. Idempoten.
func fixQuestionHTML(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("fix-question-html", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "tampilkan jumlah perubahan tanpa menyimpan")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rows, err := pool.Query(ctx, `SELECT id, payload FROM questions`)
	if err != nil {
		return err
	}
	type upd struct {
		id      uuid.UUID
		payload []byte
	}
	var todo []upd
	total := 0
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		total++
		// Normalisasi pada map generik agar field yang tidak dikenal tetap utuh.
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		if !normalizePayloadMap(m) {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil || bytes.Equal(b, raw) {
			continue
		}
		var check question.Payload
		if json.Unmarshal(b, &check) != nil {
			continue
		}
		todo = append(todo, upd{id, b})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !*dry {
		for _, u := range todo {
			if _, err := pool.Exec(ctx,
				`UPDATE questions SET payload = $2, updated_at = now() WHERE id = $1`, u.id, u.payload); err != nil {
				return fmt.Errorf("update soal %s: %w", u.id, err)
			}
		}
	}
	fmt.Printf("soal diperiksa: %d, dinormalkan: %d (dry-run=%v)\n", total, len(todo), *dry)
	if len(todo) > 0 && !*dry {
		fmt.Println("catatan: hapus cache paket (restart app atau FLUSH key paket di Redis) agar peserta melihat teks baru")
	}
	return nil
}

// normalizePayloadMap menormalkan text, options[].text, statements[].text.
func normalizePayloadMap(m map[string]any) bool {
	changed := false
	fix := func(obj map[string]any, key string) {
		if s, ok := obj[key].(string); ok {
			if n := richtext.Normalize(s); n != s {
				obj[key] = n
				changed = true
			}
		}
	}
	fix(m, "text")
	for _, list := range []string{"options", "statements"} {
		arr, _ := m[list].([]any)
		for _, it := range arr {
			if o, ok := it.(map[string]any); ok {
				fix(o, "text")
			}
		}
	}
	return changed
}
