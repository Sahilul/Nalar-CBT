package server

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

// Data lama yang berisi HTML berbahaya di pasangan/item/kategori disaring
// sebelum dikirim ke peserta; teks yang aman tetap sama persis dengan kunci.
func TestSanitizePayloadFields(t *testing.T) {
	bad := `<img src=x onerror=alert(1)>`
	p := question.Payload{
		Text:        "Soal",
		Pairs:       []question.Pair{{Left: bad, Right: "Tom's"}, {Left: "B", Right: bad}},
		Distractors: []string{bad},
		Items:       []string{bad, "a < b"},
		Columns:     []string{bad},
		Rows:        []question.MatrixRow{{Label: bad}},
		Categories:  []question.Category{{Name: bad, Items: []string{bad}}},
	}
	raw, _ := json.Marshal(p)
	out := sanitizePayload(raw, "seed", false)
	all := append(append(append(append(append([]string{}, out.Lefts...), out.Rights...), out.Items...), out.Columns...), out.Rows...)
	all = append(all, out.Categories...)
	for _, s := range all {
		if strings.Contains(strings.ToLower(s), "onerror") {
			t.Errorf("masih berbahaya: %q", s)
		}
	}
	found := false
	for _, r := range out.Rights {
		if r == "Tom's" {
			found = true
		}
	}
	if !found {
		t.Errorf("teks aman berubah: %v", out.Rights)
	}
}

// Item mengelompokkan yang dikirim ke peserta dan jawaban groups[i] dari
// klien harus bisa dipetakan kembali ke urutan kunci.
func TestCategorizeRoundTrip(t *testing.T) {
	p := question.Payload{
		Text: "Kelompokkan",
		Categories: []question.Category{
			{Name: "Buah", Items: []string{"apel", "jeruk", "mangga"}},
			{Name: "Sayur", Items: []string{"bayam", "wortel"}},
		},
	}
	key := []string{"Buah", "Buah", "Buah", "Sayur", "Sayur"}
	itemGroup := map[string]string{"apel": "Buah", "jeruk": "Buah", "mangga": "Buah", "bayam": "Sayur", "wortel": "Sayur"}
	raw, _ := json.Marshal(p)
	seed := "attempt-1" + "question-1"
	out := sanitizePayload(raw, seed, true)
	if len(out.Items) != 5 {
		t.Fatalf("jumlah item %d", len(out.Items))
	}
	// Klien menjawab benar sesuai urutan item yang diterimanya.
	client := make([]string, len(out.Items))
	for i, it := range out.Items {
		client[i] = itemGroup[it]
	}
	ans, _ := json.Marshal(map[string]any{"groups": client})
	stored := categorizeAnswerToKey(ans, seed)
	var got struct {
		Groups []string `json:"groups"`
	}
	if err := json.Unmarshal(stored, &got); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Groups, ",") != strings.Join(key, ",") {
		t.Errorf("groups tersimpan %v, mau %v", got.Groups, key)
	}
	back := categorizeAnswerToClient(stored, seed)
	var again struct {
		Groups []string `json:"groups"`
	}
	_ = json.Unmarshal(back, &again)
	if strings.Join(again.Groups, ",") != strings.Join(client, ",") {
		t.Errorf("kembali ke klien %v, mau %v", again.Groups, client)
	}
	// Jawaban tipe lain tidak berubah.
	other := json.RawMessage(`{"choice":"A"}`)
	if string(categorizeAnswerToKey(other, seed)) != string(other) {
		t.Error("jawaban tanpa groups ikut berubah")
	}
}

// Urutan awal mengurutkan tidak pernah sama dengan kuncinya: jawaban baru
// tersimpan setelah item dipindah, jadi urutan yang sudah benar akan kosong.
func TestOrderingNeverStartsSolved(t *testing.T) {
	for _, items := range [][]string{{"a", "b"}, {"a", "b", "c"}, {"a", "b", "c", "d"}} {
		raw, _ := json.Marshal(question.Payload{Text: "Urutkan", Items: items})
		seen := map[string]bool{}
		for i := range 2000 {
			got := sanitizePayload(raw, strconv.Itoa(i), true).Items
			if slices.Equal(got, items) {
				t.Fatalf("seed %d: urutan awal %v sama dengan kunci", i, got)
			}
			sorted := slices.Clone(got)
			slices.Sort(sorted)
			if !slices.Equal(sorted, items) {
				t.Fatalf("seed %d: item berubah: %v", i, got)
			}
			seen[strings.Join(got, "")] = true
		}
		if want := len(items) - 1; len(seen) < want {
			t.Fatalf("hanya %d susunan untuk %v", len(seen), items)
		}
	}
}
