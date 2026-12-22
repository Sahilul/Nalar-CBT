package server

import (
	"encoding/json"
	"fmt"
	"testing"
)

const testAttempt = "3f1d5a8e-0c3b-4f6e-9a51-7d2c1b0e9f44"

// permFor menerapkan orderSeed seperti handler /soal.
func permFor(tryNo int32, key string, n int, firstShuffled bool) []int {
	seed, shuffle := orderSeed(testAttempt, tryNo, key, n, firstShuffled)
	if !shuffle {
		return identityPerm(n)
	}
	return seedPerm(seed, n)
}

func TestOrderSeedFirstTryUnchanged(t *testing.T) {
	for _, shuffled := range []bool{false, true} {
		seed, got := orderSeed(testAttempt, 1, "bank-a", 10, shuffled)
		if seed != testAttempt+"bank-a" || got != shuffled {
			t.Fatalf("percobaan 1 harus memakai seed lama: (%q, %v)", seed, got)
		}
	}
}

func TestOrderSeedAlwaysDiffersFromPreviousTry(t *testing.T) {
	for n := 2; n <= 50; n++ {
		for _, shuffled := range []bool{false, true} {
			for try := int32(2); try <= 8; try++ {
				key := fmt.Sprintf("bank-%d", n)
				prev, cur := permFor(try-1, key, n, shuffled), permFor(try, key, n, shuffled)
				if equalPerm(prev, cur) {
					t.Fatalf("n=%d acak=%v percobaan %d sama dengan sebelumnya: %v", n, shuffled, try, cur)
				}
			}
		}
	}
}

func TestOrderSeedDeterministic(t *testing.T) {
	a, sa := orderSeed(testAttempt, 5, "q-1", 4, false)
	b, sb := orderSeed(testAttempt, 5, "q-1", 4, false)
	if a != b || sa != sb {
		t.Fatalf("seed harus sama untuk masukan sama: %q/%q", a, b)
	}
	if !sa {
		t.Fatal("percobaan ke-2 dst. selalu diacak")
	}
}

func TestOrderSeedShortSeries(t *testing.T) {
	// Deret 0 dan 1 elemen tidak bisa dibuat berbeda; seed tetap seed dasar.
	for _, n := range []int{0, 1} {
		seed, _ := orderSeed(testAttempt, 3, "q-x", n, true)
		if seed != trySeed(testAttempt, 3)+"q-x" {
			t.Fatalf("n=%d: seed %q", n, seed)
		}
	}
	if got := questionSeed(testAttempt, 1, "q-x"); got != testAttempt+"q-x" {
		t.Fatalf("questionSeed percobaan 1 = %q", got)
	}
}

func TestSanitizePayloadTryOptionsDiffer(t *testing.T) {
	for n := 2; n <= 5; n++ {
		opts := make([]map[string]string, n)
		for i := range opts {
			opts[i] = map[string]string{"key": string(rune('A' + i)), "text": fmt.Sprintf("opsi %d", i)}
		}
		raw, _ := json.Marshal(map[string]any{"text": "soal", "options": opts})
		for _, shuffled := range []bool{false, true} {
			for try := int32(2); try <= 6; try++ {
				qid := fmt.Sprintf("soal-%d", n)
				a := sanitizePayloadTry(raw, testAttempt, try-1, qid, shuffled)
				b := sanitizePayloadTry(raw, testAttempt, try, qid, shuffled)
				same := true
				for i := range a.Options {
					if a.Options[i].Key != b.Options[i].Key {
						same = false
					}
				}
				if same {
					t.Fatalf("%d opsi, acak=%v: urutan opsi percobaan %d sama dengan sebelumnya", n, shuffled, try)
				}
			}
		}
	}
}

func TestSanitizePayloadTryFirstTryMatchesOld(t *testing.T) {
	raw := json.RawMessage(`{"text":"soal","options":[{"key":"A","text":"a"},{"key":"B","text":"b"},{"key":"C","text":"c"},{"key":"D","text":"d"}]}`)
	for _, shuffled := range []bool{false, true} {
		old := sanitizePayload(raw, testAttempt+"q-9", shuffled)
		got := sanitizePayloadTry(raw, testAttempt, 1, "q-9", shuffled)
		for i := range old.Options {
			if old.Options[i].Key != got.Options[i].Key {
				t.Fatalf("acak=%v: percobaan 1 berubah dari perilaku lama", shuffled)
			}
		}
	}
}
