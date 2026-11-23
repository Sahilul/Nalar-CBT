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

	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/storage"
)

// ErrSystemBackupInvalid menandai arsip backup sistem tidak valid.
var ErrSystemBackupInvalid = errors.New("arsip backup sistem tidak valid")

// Versi format backup sistem.
const systemBackupVersion = 1

// systemTables adalah tabel yang ikut dibackup, dalam urutan dependensi.
var systemTables = []string{
	"roles",
	"permissions",
	"role_permissions",
	"users",
	"religions",
	"majors",
	"subjects",
	"subject_religions",
	"subject_majors",
	"subject_correctors",
	"groups",
	"students",
	"group_members",
	"blueprints",
	"blueprint_items",
	"question_banks",
	"question_bank_blueprint_limits",
	"questions",
	"supports",
	"question_supports",
	"media_folders",
	"medias",
	"events",
	"event_rooms",
	"event_room_members",
	"event_sessions",
	"exam_schedules",
	"exam_schedule_parts",
	"exam_schedule_students",
	"exam_attempts",
	"attempt_answers",
	"attempt_events",
	"essay_reviews",
	"devices",
	"item_statistics",
	"bank_statistics",
}

// systemManifest adalah manifest backup sistem.
type systemManifest struct {
	Version   int      `json:"version"`
	CreatedAt string   `json:"created_at"`
	Tables    []string `json:"tables"`
	Media     int      `json:"media"`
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

// Export membuat arsip zip berisi seluruh tabel dan media.
func (s *SystemBackupService) Export(ctx context.Context) ([]byte, string, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifest := systemManifest{
		Version:   systemBackupVersion,
		CreatedAt: time.Now().Format(time.RFC3339),
		Tables:    systemTables,
	}

	for _, table := range systemTables {
		data, err := s.dumpTable(ctx, table)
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

	// Media files.
	rows, err := s.pool.Query(ctx, `SELECT storage_key FROM medias ORDER BY created_at`)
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

// dumpTable mengekspor seluruh baris satu tabel sebagai JSON.
func (s *SystemBackupService) dumpTable(ctx context.Context, table string) ([]byte, error) {
	rows, err := s.pool.Query(ctx, "SELECT row_to_json(t) FROM "+table+" t")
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

// Import memulihkan seluruh sistem dari arsip zip.
// Data lama dihapus lebih dulu (TRUNCATE) lalu diisi ulang dari arsip.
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
	if manifest.Version != systemBackupVersion {
		return ErrSystemBackupInvalid
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Kosongkan tabel dalam urutan terbalik.
	for i := len(systemTables) - 1; i >= 0; i-- {
		if _, err := tx.Exec(ctx, "DELETE FROM "+systemTables[i]); err != nil {
			return fmt.Errorf("kosongkan %s: %w", systemTables[i], err)
		}
	}

	for _, table := range systemTables {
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
		for _, raw := range rows {
			if _, err := tx.Exec(ctx,
				"INSERT INTO "+table+" SELECT * FROM json_populate_record(NULL::"+table+", $1)", raw); err != nil {
				return fmt.Errorf("isi %s: %w", table, err)
			}
		}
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
