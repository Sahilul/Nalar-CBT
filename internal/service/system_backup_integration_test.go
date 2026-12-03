package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/storage"
	"nalar/internal/testutil"
)

// L3/L5: backup berisi media yang dipakai pendukung, folder dan group
// bersarang, serta setting harus bisa dipulihkan, dan sequence ikut maju.
func TestSystemBackupRoundTrip(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewSystemBackupService(pool, store)

	one := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	user := one(`INSERT INTO users (username, name, password_hash, role_id) VALUES ('uji_backup', 'Guru', 'x', (SELECT id FROM roles WHERE code = 'admin')) RETURNING id`)
	subject := one(`INSERT INTO subjects (code, name) VALUES ('UJI-BK', 'Mapel uji') RETURNING id`)
	bank := one(`INSERT INTO question_banks (code, name, subject_id, author_id) VALUES ('UJI-BK1', 'Bank', $1, $2) RETURNING id`, subject, user)

	// Folder dan group anak berada sebelum induknya di tabel (induk diubah
	// setelah anak dibuat), jadi urutan dump tidak bisa diandalkan.
	parentFolder := one(`INSERT INTO media_folders (name) VALUES ('Induk') RETURNING id`)
	childFolder := one(`INSERT INTO media_folders (name, parent_id) VALUES ('Anak', $1) RETURNING id`, parentFolder)
	testutil.MustExec(t, pool, `UPDATE media_folders SET name = 'Induk 2' WHERE id = $1`, parentFolder)
	parentGroup := one(`INSERT INTO groups (name) VALUES ('Kelas XII') RETURNING id`)
	one(`INSERT INTO groups (name, parent_id) VALUES ('XII IPA 1', $1) RETURNING id`, parentGroup)
	testutil.MustExec(t, pool, `UPDATE groups SET name = 'Kelas XII.' WHERE id = $1`, parentGroup)

	media := one(`INSERT INTO medias (folder_id, name, storage_key, mime, size_bytes, kind, uploaded_by)
		VALUES ($1, 'gambar.png', 'uji/gambar.png', 'image/png', 3, 'image', $2) RETURNING id`, childFolder, user)
	if err := store.Put(ctx, "uji/gambar.png", bytes.NewReader([]byte("png")), 3, "image/png"); err != nil {
		t.Fatal(err)
	}
	one(`INSERT INTO supports (bank_id, code, kind, name, media_id) VALUES ($1, 'R1', 'image', 'Gambar', $2) RETURNING id`, bank, media)
	testutil.MustExec(t, pool, `INSERT INTO religions (code, name) VALUES ('uji-agama', 'Agama uji')`)
	testutil.MustExec(t, pool, `INSERT INTO settings (key, value) VALUES ('school.name', 'SMA Uji') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)

	data, _, err := svc.Export(ctx)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if err := svc.Import(ctx, data); err != nil {
		t.Fatalf("Import: %v", err)
	}

	count := func(sql string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM supports WHERE media_id IS NOT NULL`); n != 1 {
		t.Errorf("pendukung dengan media = %d, mau 1", n)
	}
	if n := count(`SELECT count(*) FROM media_folders WHERE parent_id IS NOT NULL`); n != 1 {
		t.Errorf("folder anak = %d, mau 1", n)
	}
	if n := count(`SELECT count(*) FROM groups WHERE parent_id IS NOT NULL`); n != 1 {
		t.Errorf("group anak = %d, mau 1", n)
	}
	if n := count(`SELECT count(*) FROM settings WHERE key = 'school.name' AND value = 'SMA Uji'`); n != 1 {
		t.Error("setting tidak ikut dipulihkan")
	}
	// Sequence maju: agama baru tidak bentrok dengan id yang dipulihkan.
	testutil.MustExec(t, pool, `INSERT INTO religions (code, name) VALUES ('uji-agama-2', 'Agama baru')`)
	testutil.MustExec(t, pool, `INSERT INTO roles (code, name) VALUES ('uji_role', 'Role baru')`)
}

// L5: backup dari versi skema lain ditolak dengan pesan yang jelas.
func TestSystemBackupRejectsOtherSchema(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewSystemBackupService(pool, store)
	data, _, err := svc.Export(ctx)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	old := rewriteManifest(t, data, func(m map[string]any) { m["schema_version"] = 33 })
	if err := svc.Import(ctx, old); !errors.Is(err, ErrSystemBackupVersion) {
		t.Fatalf("skema lain harus ErrSystemBackupVersion, dapat %v", err)
	}
	legacy := rewriteManifest(t, data, func(m map[string]any) { m["version"] = 1; delete(m, "schema_version") })
	if err := svc.Import(ctx, legacy); !errors.Is(err, ErrSystemBackupVersion) {
		t.Fatalf("format lama harus ErrSystemBackupVersion, dapat %v", err)
	}
}

func rewriteManifest(t *testing.T, data []byte, edit func(map[string]any)) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "manifest.json" {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			edit(m)
			b, _ = json.Marshal(m)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(b)
	}
	_ = zw.Close()
	return out.Bytes()
}

// L3: urutan restore mengikuti foreign key; rujukan ke diri sendiri tidak
// membuat urutan macet.
func TestRestoreOrder(t *testing.T) {
	tables := []string{"supports", "groups", "medias", "media_folders", "users", "roles"}
	edges := []fkEdge{
		{"supports", "medias"}, {"medias", "media_folders"}, {"medias", "users"},
		{"media_folders", "media_folders"}, {"groups", "groups"}, {"users", "roles"},
		{"audit_logs", "users"},
	}
	order := restoreOrder(tables, edges)
	pos := map[string]int{}
	for i, t := range order {
		pos[t] = i
	}
	if len(order) != len(tables) {
		t.Fatalf("order = %v", order)
	}
	for _, e := range edges {
		if e.child == e.parent || e.child == "audit_logs" {
			continue
		}
		if pos[e.parent] > pos[e.child] {
			t.Errorf("%s harus sebelum %s: %v", e.parent, e.child, order)
		}
	}
	if !selfReferencing("groups", edges) || selfReferencing("medias", edges) {
		t.Error("selfReferencing salah")
	}
}
