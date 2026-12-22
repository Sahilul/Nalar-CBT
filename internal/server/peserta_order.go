package server

import (
	"encoding/json"
	"strconv"
)

// Urutan soal dan opsi per percobaan (docs/spec/ulang-otomatis.md 4.3).
//
// Percobaan 1 memakai seed lama (ID attempt + kunci deret) dan mengikuti
// setting acak jadwal, jadi ujian yang berjalan saat rilis tidak berubah
// urutannya. Percobaan ke-2 dan seterusnya selalu diacak dengan seed baru,
// dan seed diberi garam sampai urutannya berbeda dari percobaan sebelumnya.

// maxSalt membatasi pencarian seed yang berbeda. Untuk n >= 2 peluang sama
// paling besar 1/2, jadi batas ini praktis tidak pernah tercapai.
const maxSalt = 64

// trySeed adalah seed dasar satu percobaan.
func trySeed(attemptID string, tryNo int32) string {
	if tryNo <= 1 {
		return attemptID
	}
	return attemptID + "#" + strconv.Itoa(int(tryNo))
}

// orderSeed mengembalikan seed dan apakah satu deret diacak pada percobaan
// tryNo. key menandai deretnya: bank_id untuk urutan soal satu part,
// question_id untuk opsi satu soal. n adalah panjang deret, firstShuffled
// setting acak jadwal (berlaku untuk percobaan 1).
func orderSeed(attemptID string, tryNo int32, key string, n int, firstShuffled bool) (string, bool) {
	seed := attemptID + key
	if tryNo <= 1 {
		return seed, firstShuffled
	}
	prev := identityPerm(n)
	if firstShuffled {
		prev = seedPerm(seed, n)
	}
	for t := int32(2); t <= tryNo; t++ {
		base := trySeed(attemptID, t) + key
		seed = base
		cur := seedPerm(seed, n)
		for k := 1; n > 1 && equalPerm(cur, prev) && k <= maxSalt; k++ {
			seed = base + "~" + strconv.Itoa(k)
			cur = seedPerm(seed, n)
		}
		prev = cur
	}
	return seed, true
}

// sanitizePayloadTry memanggil sanitizePayload dengan seed percobaan. Opsi
// pilihan ganda dijamin berurutan beda dari percobaan sebelumnya; deret lain
// (pasangan, item, pernyataan) ikut seed baru tanpa jaminan.
func sanitizePayloadTry(raw json.RawMessage, attemptID string, tryNo int32, questionID string, shuffleOpt bool) clientPayload {
	var probe struct {
		Options []json.RawMessage `json:"options"`
	}
	_ = json.Unmarshal(raw, &probe)
	seed, shuffle := orderSeed(attemptID, tryNo, questionID, len(probe.Options), shuffleOpt)
	return sanitizePayload(raw, seed, shuffle)
}

// questionSeed adalah seed soal tanpa opsi pada percobaan tryNo, dipakai
// memetakan jawaban Mengelompokkan (soal itu tidak punya opsi, jadi seed-nya
// tidak pernah diberi garam).
func questionSeed(attemptID string, tryNo int32, questionID string) string {
	seed, _ := orderSeed(attemptID, tryNo, questionID, 0, false)
	return seed
}

func identityPerm(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return p
}

// seedPerm adalah permutasi yang dihasilkan seededShuffle untuk n elemen;
// sama dengan pengacakan opsi pertama di sanitizePayload.
func seedPerm(seed string, n int) []int {
	p := identityPerm(n)
	seededShuffle(n, seed, func(i, j int) { p[i], p[j] = p[j], p[i] })
	return p
}

func equalPerm(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
