package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Media yang dirujuk teks soal ikut terbawa backup, dan ID-nya dipetakan ke
// ID baru saat restore.
func TestBackupMediaRefs(t *testing.T) {
	a := "9850ed36-7414-4895-bb06-e4ada6c29c3e"
	b := "1F7C2E1A-0000-4000-8000-000000000001"
	payload := []byte(`{"text":"<p><img src=\"/dapur/media/` + a + `/file\" data-media-id=\"` + a + `\"></p>","audio_id":"` + b + `"}`)
	ids := map[string]bool{}
	collectMediaIDs(payload, ids)
	if !ids[a] || !ids[strings.ToLower(b)] || len(ids) != 2 {
		t.Fatalf("ID media = %v", ids)
	}
	na, nb := uuid.New(), uuid.New()
	out := string(remapMediaIDs(payload, map[string]uuid.UUID{a: na, strings.ToLower(b): nb}))
	if strings.Contains(out, a) {
		t.Errorf("ID lama masih ada: %s", out)
	}
	if !strings.Contains(out, "/dapur/media/"+na.String()+"/file") || !strings.Contains(out, `"audio_id":"`+nb.String()+`"`) {
		t.Fatalf("hasil pemetaan = %s", out)
	}
}

// Soal dari arsip disaring seperti soal dari editor.
func TestNormalizeRestored(t *testing.T) {
	p := []byte(`{"text":"<p>a</p><img src=x onerror=alert(1)>","pairs":[{"left":"<img src=x onerror=alert(1)>","right":"b"}]}`)
	k := []byte(`{"pairs":[{"left":"<img src=x onerror=alert(1)>","right":"b"}]}`)
	pb, kb, err := normalizeRestored(p, k)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pb), "onerror") || strings.Contains(string(kb), "onerror") {
		t.Fatalf("masih berbahaya: %s / %s", pb, kb)
	}
	if _, _, err := normalizeRestored([]byte(`{`), nil); err == nil {
		t.Error("payload rusak diterima")
	}
}

// Key storage selalu baru dan diturunkan dari MIME, bukan dari ID manifest.
func TestMediaStorageKey(t *testing.T) {
	k := mediaStorageKey("image/png")
	if !strings.HasPrefix(k, "media/") || !strings.HasSuffix(k, ".png") || strings.Contains(k, "..") {
		t.Fatalf("key = %q", k)
	}
	if mediaStorageKey("image/png") == k {
		t.Error("key tidak unik")
	}
	if !strings.HasSuffix(mediaStorageKey("image/jpeg"), ".jpg") {
		t.Error("ekstensi jpeg salah")
	}
}
