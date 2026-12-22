package legacy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/domain/question"
	"nalar/internal/richtext"
	"nalar/internal/service"
)

// Stats adalah ringkasan hasil impor.
type Stats struct {
	Religions int
	Majors    int
	Subjects  int
	Students  int
	Banks     int
	Questions int
	Skipped   int
}

// Importer membaca dump SQL aplikasi referensi dan menyalin data master.
type Importer struct {
	pool *pgxpool.Pool
}

// NewImporter membuat Importer.
func NewImporter(pool *pgxpool.Pool) *Importer {
	return &Importer{pool: pool}
}

// insertRe mencocokkan satu baris INSERT INTO public.<tabel> (...) VALUES (...);
var insertRe = regexp.MustCompile(`(?i)^INSERT INTO public\.([a-z_]+)\s*\(([^)]*)\)\s*VALUES\s*\((.*)\);\s*$`)

// Run mengimpor data dari berkas dump.
func (im *Importer) Run(ctx context.Context, path string) (Stats, error) {
	f, err := os.Open(path)
	if err != nil {
		return Stats{}, err
	}
	defer f.Close()
	return im.RunReader(ctx, f)
}

// RunReader mengimpor data dari reader dump.
func (im *Importer) RunReader(ctx context.Context, r io.Reader) (Stats, error) {
	var st Stats
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)

	// Kumpulkan baris INSERT per tabel.
	rows := map[string][][]string{}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(strings.ToUpper(line), "INSERT INTO PUBLIC.") {
			continue
		}
		m := insertRe.FindStringSubmatch(line)
		if m == nil {
			st.Skipped++
			continue
		}
		table := strings.ToLower(m[1])
		cols := splitColumns(m[2])
		vals, ok := splitValues(m[3])
		if !ok || len(vals) != len(cols) {
			st.Skipped++
			continue
		}
		rows[table] = append(rows[table], vals)
	}
	if err := sc.Err(); err != nil {
		return st, err
	}

	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return st, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Agama.
	for _, v := range rows["agamas"] {
		// id, kode, nama, created_at, updated_at
		if len(v) < 3 {
			st.Skipped++
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO religions (code, name) VALUES ($1, $2)
			ON CONFLICT (code) DO NOTHING`, v[1], v[2]); err != nil {
			return st, fmt.Errorf("agama %s: %w", v[1], err)
		}
		st.Religions++
	}

	// Jurusan.
	for _, v := range rows["jurusans"] {
		if len(v) < 3 {
			st.Skipped++
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO majors (code, name) VALUES ($1, $2)
			ON CONFLICT (code) DO NOTHING`, v[1], v[2]); err != nil {
			return st, fmt.Errorf("jurusan %s: %w", v[1], err)
		}
		st.Majors++
	}

	// ID lama (bukan uuid) dipetakan ke ID baru; baris lain merujuk ID lama.
	subjectIDs := map[string]uuid.UUID{}
	bankIDs := map[string]uuid.UUID{}

	// Matpel.
	for _, v := range rows["matpels"] {
		// id, kode_mapel, jurusan_id, agama_id, correctors, nama, created_at, updated_at
		if len(v) < 6 {
			st.Skipped++
			continue
		}
		code, name := v[1], v[5]
		var subjectID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO subjects (code, name) VALUES ($1, $2)
			ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name
			RETURNING id`, code, name).Scan(&subjectID)
		if err != nil {
			return st, fmt.Errorf("matpel %s: %w", code, err)
		}
		subjectIDs[v[0]] = subjectID
		st.Subjects++
	}

	// Peserta. Password aplikasi lama tersimpan sebagai hash bcrypt, jadi semua
	// peserta memakai password bawaan.
	hash, err := auth.HashPassword(service.DefaultStudentPassword)
	if err != nil {
		return st, err
	}
	for _, v := range rows["pesertas"] {
		// id, sesi, no_ujian, agama_id, jurusan_id, nama, password, api_token,
		// status, block_reason, antiblock, created_at, updated_at, ava, blocked_at
		if len(v) < 7 {
			st.Skipped++
			continue
		}
		examNo, name := service.NormalizeExamNo(v[2]), v[5]
		if examNo == "" || name == "" {
			st.Skipped++
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO students (exam_no, name, password_hash, password) VALUES ($1, $2, $3, $4)
			ON CONFLICT (exam_no) DO NOTHING`, examNo, name, hash, service.DefaultStudentPassword); err != nil {
			return st, fmt.Errorf("peserta %s: %w", examNo, err)
		}
		st.Students++
	}

	// Bank soal.
	for _, v := range rows["banksoals"] {
		// id, kode_banksoal, key_lock, lock_by, persen, matpel_id, author, ...
		if len(v) < 7 {
			st.Skipped++
			continue
		}
		code := v[1]
		subjectUUID, ok := subjectIDs[v[5]]
		if !ok {
			st.Skipped++
			continue
		}
		var authorUUID, bankUUID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM users ORDER BY created_at LIMIT 1`).Scan(&authorUUID); err != nil {
			return st, errors.New("tidak ada user untuk author bank soal")
		}
		// Bank dengan kode sama yang sudah ada dipakai ulang.
		if err := tx.QueryRow(ctx, `
			INSERT INTO question_banks (code, name, subject_id, author_id)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (code) DO UPDATE SET code = EXCLUDED.code
			RETURNING id`,
			code, "Bank "+code, subjectUUID, authorUUID).Scan(&bankUUID); err != nil {
			return st, fmt.Errorf("bank %s: %w", code, err)
		}
		bankIDs[v[0]] = bankUUID
		st.Banks++
	}

	// Soal.
	for _, v := range rows["soals"] {
		// id, banksoal_id, tipe_soal, pertanyaan, layout, created_at, updated_at,
		// competence_item_id, absolute_eval, case_sensitive, supports, sequence, paper_answer
		if len(v) < 4 {
			st.Skipped++
			continue
		}
		bankUUID, ok := bankIDs[v[1]]
		if !ok {
			st.Skipped++
			continue
		}
		qtype, err := strconv.Atoi(v[2])
		if err != nil || !question.LegacyType(question.Type(qtype)).Valid() { //nolint:gosec // dicek Valid
			st.Skipped++
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO questions (bank_id, question_type, payload)
			VALUES ($1, $2, jsonb_build_object('text', $3::text))`,
			bankUUID, int16(question.LegacyType(question.Type(qtype))), richtext.Normalize(v[3])); err != nil { //nolint:gosec // tipe 1..16
			return st, fmt.Errorf("soal bank %s: %w", v[1], err)
		}
		st.Questions++
	}

	if err := tx.Commit(ctx); err != nil {
		return st, err
	}
	return st, nil
}

// splitColumns memecah daftar kolom INSERT.
func splitColumns(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.Trim(strings.TrimSpace(p), `"`))
	}
	return out
}

// splitValues memecah daftar nilai INSERT dengan menghormati tanda kutip.
func splitValues(s string) ([]string, bool) {
	var (
		out     []string
		cur     strings.Builder
		inQuote bool
	)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'':
			if inQuote && i+1 < len(s) && s[i+1] == '\'' {
				cur.WriteByte('\'')
				i++
				continue
			}
			inQuote = !inQuote
		case ch == ',' && !inQuote:
			out = append(out, normalizeValue(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	if inQuote {
		return nil, false
	}
	out = append(out, normalizeValue(cur.String()))
	return out, true
}

// normalizeValue mengubah literal SQL menjadi nilai teks biasa.
func normalizeValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "NULL" || v == "null" {
		return ""
	}
	return v
}
