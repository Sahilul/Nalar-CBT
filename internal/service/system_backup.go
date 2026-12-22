package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/storage"
)

// ErrSystemBackupInvalid menandai arsip backup sistem tidak valid.
var ErrSystemBackupInvalid = errors.New("arsip backup sistem tidak valid")

// ErrSystemBackupVersion menandai backup dibuat oleh versi aplikasi lain.
var ErrSystemBackupVersion = errors.New("versi backup tidak cocok")

// Versi format backup sistem. Versi 2 menambah schema_version (versi migrasi
// database) dan tabel settings, shortcuts, schedule_messages.
const systemBackupVersion = 2

// systemTables adalah tabel yang ikut dibackup. Urutan isi saat restore
// dihitung dari foreign key di database (lihat restoreOrder); urutan di sini
// dipakai sebagai urutan dasar. exam_tokens (token sementara) dan audit_logs
// (riwayat server ini) sengaja tidak ikut.
var systemTables = []string{
	"roles",
	"permissions",
	"role_permissions",
	"users",
	"settings",
	"shortcuts",
	"religions",
	"majors",
	"subjects",
	"subject_religions",
	"subject_majors",
	"subject_correctors",
	"groups",
	"exam_sessions",
	"students",
	"group_members",
	"blueprints",
	"blueprint_items",
	"question_banks",
	"question_bank_blueprint_limits",
	"questions",
	"media_folders",
	"medias",
	"supports",
	"question_supports",
	"events",
	"event_rooms",
	"event_room_members",
	"exam_schedules",
	"exam_schedule_parts",
	"exam_schedule_groups",
	"schedule_messages",
	"exam_attempts",
	"attempt_tries",
	"attempt_answers",
	"attempt_events",
	"essay_reviews",
	"ai_grading_jobs",
	"devices",
	"item_statistics",
	"bank_statistics",
}

// systemManifest adalah manifest backup sistem.
type systemManifest struct {
	Version int `json:"version"`
	// SchemaVersion adalah versi migrasi goose database saat backup dibuat.
	// Restore hanya diizinkan ke database dengan versi yang sama.
	SchemaVersion int64    `json:"schema_version"`
	CreatedAt     string   `json:"created_at"`
	Tables        []string `json:"tables"`
	Media         int      `json:"media"`
}

// SystemBackupService menangani backup dan restore seluruh sistem.
type SystemBackupService struct {
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewSystemBackupService membuat SystemBackupService.
func NewSystemBackupService(pool *pgxpool.Pool, store storage.Storage) *SystemBackupService {
	return &SystemBackupService{pool: pool, store: store}
}

// querier adalah bagian pgx yang dipakai dump (pool atau transaksi).
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// schemaVersion membaca versi migrasi goose terakhir yang terpasang.
func schemaVersion(ctx context.Context, q querier) (int64, error) {
	var v int64
	err := q.QueryRow(ctx, "SELECT COALESCE(max(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&v)
	return v, err
}

// Export membuat arsip zip berisi seluruh tabel dan media. Semua tabel dibaca
// dalam satu transaksi REPEATABLE READ supaya isinya satu potret yang
// konsisten walau ada ujian yang sedang berjalan.
func (s *SystemBackupService) Export(ctx context.Context) ([]byte, string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ver, err := schemaVersion(ctx, tx)
	if err != nil {
		return nil, "", fmt.Errorf("baca versi skema: %w", err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifest := systemManifest{
		Version:       systemBackupVersion,
		SchemaVersion: ver,
		CreatedAt:     time.Now().Format(time.RFC3339),
		Tables:        systemTables,
	}

	for _, table := range systemTables {
		data, err := dumpTable(ctx, tx, table)
		if err != nil {
			return nil, "", fmt.Errorf("dump %s: %w", table, err)
		}
		w, err := zw.Create("data/" + table + ".json")
		if err != nil {
			return nil, "", err
		}
		if _, err := w.Write(data); err != nil {
			return nil, "", err
		}
	}

	// Berkas media soal dan foto peserta.
	rows, err := tx.Query(ctx, `SELECT storage_key FROM medias
		UNION SELECT photo_path FROM students WHERE photo_path <> ''
		ORDER BY 1`)
	if err != nil {
		return nil, "", err
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, "", err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	// Transaksi baca selesai; berkas media dibaca dari storage.
	_ = tx.Rollback(ctx)
	for _, key := range keys {
		rc, gerr := s.store.Get(ctx, key)
		if gerr != nil {
			continue
		}
		w, cerr := zw.Create("media/" + key)
		if cerr != nil {
			rc.Close()
			return nil, "", cerr
		}
		if _, cerr := io.Copy(w, rc); cerr != nil {
			rc.Close()
			return nil, "", cerr
		}
		rc.Close()
	}
	manifest.Media = len(keys)

	mf, err := zw.Create("manifest.json")
	if err != nil {
		return nil, "", err
	}
	enc, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, "", err
	}
	if _, err := mf.Write(enc); err != nil {
		return nil, "", err
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("nalar-backup-%s.zip", time.Now().Format("20060102-150405"))
	return buf.Bytes(), filename, nil
}

// dumpTable mengekspor seluruh baris satu tabel sebagai array JSON.
func dumpTable(ctx context.Context, q querier, table string) ([]byte, error) {
	rows, err := q.Query(ctx, "SELECT row_to_json(t) FROM "+pgx.Identifier{table}.Sanitize()+" t")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]json.RawMessage, 0, 64)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return json.Marshal(out)
}

// fkEdge adalah satu foreign key: tabel child merujuk tabel parent.
type fkEdge struct{ child, parent string }

// restoreOrder mengurutkan tabel supaya tabel yang dirujuk (parent) diisi
// lebih dulu, memakai foreign key yang ada di database. Rujukan ke tabel
// sendiri (groups.parent_id, media_folders.parent_id) diabaikan di sini;
// baris satu tabel diisi dalam satu perintah INSERT, jadi FK-nya baru dicek
// setelah semua baris masuk. Bila ada siklus, sisa tabel ditaruh di belakang
// dengan urutan dasar.
func restoreOrder(tables []string, edges []fkEdge) []string {
	in := make(map[string]bool, len(tables))
	for _, t := range tables {
		in[t] = true
	}
	parents := make(map[string]map[string]bool, len(tables))
	for _, e := range edges {
		if e.child == e.parent || !in[e.child] || !in[e.parent] {
			continue
		}
		if parents[e.child] == nil {
			parents[e.child] = map[string]bool{}
		}
		parents[e.child][e.parent] = true
	}
	done := make(map[string]bool, len(tables))
	out := make([]string, 0, len(tables))
	for len(out) < len(tables) {
		progressed := false
		for _, t := range tables {
			if done[t] {
				continue
			}
			ready := true
			for p := range parents[t] {
				if !done[p] {
					ready = false
					break
				}
			}
			if ready {
				done[t] = true
				out = append(out, t)
				progressed = true
			}
		}
		if !progressed {
			for _, t := range tables {
				if !done[t] {
					done[t] = true
					out = append(out, t)
				}
			}
		}
	}
	return out
}

// foreignKeys membaca semua foreign key antartabel di schema public.
func foreignKeys(ctx context.Context, q querier) ([]fkEdge, error) {
	rows, err := q.Query(ctx, `SELECT c.conrelid::regclass::text, c.confrelid::regclass::text
		FROM pg_constraint c
		WHERE c.contype = 'f' AND c.connamespace = 'public'::regnamespace`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fkEdge
	for rows.Next() {
		var e fkEdge
		if err := rows.Scan(&e.child, &e.parent); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// resetSequences menyetel ulang sequence (serial) tabel yang dipulihkan ke
// nilai id terbesar + 1, supaya data baru berikutnya tidak bentrok.
func resetSequences(ctx context.Context, tx pgx.Tx, tables []string) error {
	rows, err := tx.Query(ctx, `SELECT t.relname, a.attname, s.oid::regclass::text
		FROM pg_class s
		JOIN pg_depend d ON d.objid = s.oid AND d.classid = 'pg_class'::regclass
		     AND d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i')
		JOIN pg_class t ON t.oid = d.refobjid
		JOIN pg_namespace n ON n.oid = t.relnamespace AND n.nspname = 'public'
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = d.refobjsubid
		WHERE s.relkind = 'S' AND t.relname = ANY($1)`, tables)
	if err != nil {
		return err
	}
	type seq struct{ table, col, name string }
	var seqs []seq
	for rows.Next() {
		var q seq
		if err := rows.Scan(&q.table, &q.col, &q.name); err != nil {
			rows.Close()
			return err
		}
		seqs = append(seqs, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, q := range seqs {
		sql := "SELECT setval($1::regclass, COALESCE((SELECT max(" + pgx.Identifier{q.col}.Sanitize() + ") FROM " +
			pgx.Identifier{q.table}.Sanitize() + "), 0) + 1, false)"
		if _, err := tx.Exec(ctx, sql, q.name); err != nil {
			return fmt.Errorf("reset sequence %s: %w", q.name, err)
		}
	}
	return nil
}

// restoreChunk adalah jumlah baris per perintah INSERT saat restore.
const restoreChunk = 1000

// Import memulihkan seluruh sistem dari arsip zip.
// Data lama dihapus lebih dulu lalu diisi ulang dari arsip, dalam satu
// transaksi: bila satu tabel gagal, database kembali seperti semula.
func (s *SystemBackupService) Import(ctx context.Context, data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ErrSystemBackupInvalid
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	mf, ok := files["manifest.json"]
	if !ok {
		return ErrSystemBackupInvalid
	}
	rc, err := mf.Open()
	if err != nil {
		return ErrSystemBackupInvalid
	}
	var manifest systemManifest
	if err := json.NewDecoder(rc).Decode(&manifest); err != nil {
		rc.Close()
		return ErrSystemBackupInvalid
	}
	rc.Close()
	cur, err := schemaVersion(ctx, s.pool)
	if err != nil {
		return fmt.Errorf("baca versi skema: %w", err)
	}
	if err := checkBackupVersion(manifest, cur); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	edges, err := foreignKeys(ctx, tx)
	if err != nil {
		return fmt.Errorf("baca foreign key: %w", err)
	}
	order := restoreOrder(systemTables, edges)

	// Kosongkan tabel dari child ke parent.
	for i := len(order) - 1; i >= 0; i-- {
		if _, err := tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{order[i]}.Sanitize()); err != nil {
			return fmt.Errorf("kosongkan %s: %w", order[i], err)
		}
	}

	for _, table := range order {
		f, ok := files["data/"+table+".json"]
		if !ok {
			continue
		}
		fr, err := f.Open()
		if err != nil {
			return err
		}
		var rows []json.RawMessage
		if err := json.NewDecoder(fr).Decode(&rows); err != nil {
			fr.Close()
			return fmt.Errorf("baca %s: %w", table, err)
		}
		fr.Close()
		// Tabel yang merujuk dirinya sendiri diisi dalam satu perintah,
		// supaya urutan induk-anak di arsip tidak berpengaruh.
		chunk := restoreChunk
		if selfReferencing(table, edges) {
			chunk = len(rows)
		}
		ident := pgx.Identifier{table}.Sanitize()
		for start := 0; start < len(rows); start += chunk {
			end := min(start+chunk, len(rows))
			batch, err := json.Marshal(rows[start:end])
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				"INSERT INTO "+ident+" SELECT * FROM json_populate_recordset(NULL::"+ident+", $1)", batch); err != nil {
				return fmt.Errorf("isi %s: %w", table, err)
			}
		}
	}
	if err := resetSequences(ctx, tx, order); err != nil {
		return err
	}

	// Media files.
	for name, f := range files {
		if len(name) < 7 || name[:6] != "media/" {
			continue
		}
		key := name[6:]
		fr, err := f.Open()
		if err != nil {
			return err
		}
		if err := s.store.Put(ctx, key, fr, ClampInt64(f.UncompressedSize64), ""); err != nil {
			fr.Close()
			return err
		}
		fr.Close()
	}

	return tx.Commit(ctx)
}

// checkBackupVersion menolak backup dari format atau versi skema database
// yang berbeda dengan server ini, dengan pesan yang bisa ditindaklanjuti.
func checkBackupVersion(m systemManifest, current int64) error {
	if m.Version != systemBackupVersion || m.SchemaVersion == 0 {
		return fmt.Errorf("%w: backup ini dibuat oleh versi aplikasi lama. Pulihkan di server dengan versi aplikasi yang sama dengan saat backup dibuat, lalu buat backup baru", ErrSystemBackupVersion)
	}
	if m.SchemaVersion != current {
		return fmt.Errorf("%w: backup dibuat pada database versi %d, server ini versi %d. Pulihkan di server dengan versi aplikasi yang sama dengan saat backup dibuat", ErrSystemBackupVersion, m.SchemaVersion, current)
	}
	return nil
}

// selfReferencing melaporkan apakah tabel punya foreign key ke dirinya sendiri.
func selfReferencing(table string, edges []fkEdge) bool {
	for _, e := range edges {
		if e.child == table && e.parent == table {
			return true
		}
	}
	return false
}
