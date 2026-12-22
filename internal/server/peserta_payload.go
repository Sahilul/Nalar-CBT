package server

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"math/rand"
	"regexp"
	"slices"

	"nalar/internal/domain/question"
	"nalar/internal/richtext"
)

type clientOption struct {
	Key     string `json:"key"`
	Text    string `json:"text"`
	MediaID string `json:"media_id,omitempty"`
}

type clientPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// clientPayload adalah payload soal yang aman dikirim ke peserta: tanpa
// kunci jawaban, dengan opsi turunan yang sudah diacak.
type clientPayload struct {
	Text       string         `json:"text,omitempty"`
	MediaID    string         `json:"media_id,omitempty"`
	AudioID    string         `json:"audio_id,omitempty"`
	MaxPlay    int            `json:"max_play,omitempty"`
	Layout     string         `json:"layout,omitempty"`
	ImageID    string         `json:"image_id,omitempty"`
	ClozeText  string         `json:"cloze_text,omitempty"`
	Options    []clientOption `json:"options,omitempty"`
	Lefts      []string       `json:"lefts,omitempty"`
	Rights     []string       `json:"rights,omitempty"`
	Items      []string       `json:"items,omitempty"`
	Statements []string       `json:"statements,omitempty"`
	Columns    []string       `json:"columns,omitempty"`
	Rows       []string       `json:"rows,omitempty"`
	Categories []string       `json:"categories,omitempty"`
	BlankCount int            `json:"blank_count,omitempty"`
	Points     []clientPoint  `json:"points,omitempty"`
	LabelKeys  []string       `json:"label_keys,omitempty"`
}

// sanitizePayload membuang kunci jawaban dari payload soal. Urutan acak
// ditentukan oleh seed (attempt + soal) agar stabil saat peserta memuat ulang.
func sanitizePayload(raw json.RawMessage, seed string, shuffleOpt bool) clientPayload {
	var p question.Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return clientPayload{}
	}
	return clientView(p, seed, shuffleOpt, pesertaMediaURLs)
}

// clientView adalah isi sanitizePayload, dipakai juga oleh cetak naskah.
// mediaURL menyesuaikan URL gambar di teks soal dan opsi dengan pembacanya.
func clientView(p question.Payload, seed string, shuffleOpt bool, mediaURL func(string) string) clientPayload {
	rng := seededRand(seed)
	shuffle := func(s []string) {
		rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
	}
	out := clientPayload{
		Text: mediaURL(richtext.Normalize(p.Text)), MediaID: p.MediaID, AudioID: p.AudioID, MaxPlay: p.MaxPlay,
		Layout: p.Layout, ImageID: p.ImageID, ClozeText: p.ClozeText,
		Columns: fieldAll(p.Columns), BlankCount: len(p.Blanks),
	}
	for _, o := range p.Options {
		out.Options = append(out.Options, clientOption{Key: o.Key, Text: mediaURL(richtext.Normalize(o.Text)), MediaID: o.MediaID})
	}
	if shuffleOpt {
		rng.Shuffle(len(out.Options), func(i, j int) { out.Options[i], out.Options[j] = out.Options[j], out.Options[i] })
	}
	// Teks pasangan, item, dan kategori disaring (data lama bisa berisi HTML
	// berbahaya). richtext.Field tidak mengubah teks yang aman, jadi tetap
	// cocok dengan kunci.
	for _, pr := range p.Pairs {
		out.Lefts = append(out.Lefts, richtext.Field(pr.Left))
		out.Rights = append(out.Rights, richtext.Field(pr.Right))
	}
	out.Rights = append(out.Rights, fieldAll(p.Distractors)...)
	out.Rights = uniqueStrings(out.Rights)
	shuffle(out.Rights)
	if len(p.Items) > 0 {
		out.Items = fieldAll(p.Items)
		shuffle(out.Items)
		// p.Items berurutan sesuai kunci (ListQuestionsForPaket). Jawaban baru
		// tersimpan setelah item dipindah, jadi urutan awal tidak boleh benar.
		if slices.Equal(out.Items, fieldAll(p.Items)) {
			out.Items = append(out.Items[1:], out.Items[0])
		}
	}
	for _, s := range p.Statements {
		out.Statements = append(out.Statements, richtext.Normalize(s.Text))
	}
	for _, r := range p.Rows {
		out.Rows = append(out.Rows, richtext.Field(r.Label))
	}
	for _, c := range p.Categories {
		out.Categories = append(out.Categories, richtext.Field(c.Name))
	}
	// Item kelompok: urutan asli tersusun per kategori sehingga membocorkan
	// kunci. Item dikirim dalam urutan acak berseed; jawaban groups[i] dari
	// klien dipetakan kembali ke urutan asli oleh categorizeAnswerToKey.
	if len(p.Categories) > 0 {
		var flat []string
		for _, c := range p.Categories {
			flat = append(flat, fieldAll(c.Items)...)
		}
		out.Items = make([]string, len(flat))
		for i, src := range categorizeOrder(seed, len(flat)) {
			out.Items[i] = flat[src]
		}
	}
	for _, l := range p.Labels {
		out.Points = append(out.Points, clientPoint{X: l.X, Y: l.Y})
		out.LabelKeys = append(out.LabelKeys, l.Key)
	}
	out.LabelKeys = uniqueStrings(out.LabelKeys)
	shuffle(out.LabelKeys)
	return out
}

// fieldAll menyalin xs dengan setiap isian disaring richtext.Field.
func fieldAll(xs []string) []string {
	if len(xs) == 0 {
		return nil
	}
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = richtext.Field(x)
	}
	return out
}

// categorizeShuffle menyalakan pengacakan item mengelompokkan di server
// (N8). Hanya boleh true bila simpan jawaban memanggil
// categorizeAnswerToKey dan muat jawaban memanggil categorizeAnswerToClient;
// tanpa itu groups[i] dari klien tidak lagi sejajar dengan kunci.
const categorizeShuffle = true

// categorizeOrder mengembalikan urutan item mengelompokkan untuk peserta:
// item ke-i di klien adalah item asli ke-order[i]. Hanya bergantung pada
// seed (attempt + soal) dan jumlah item, sehingga server bisa memetakan
// jawaban tanpa memuat soal.
func categorizeOrder(seed string, n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	if categorizeShuffle && n > 1 {
		seededRand(seed+"|kelompok").Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	return order
}

// categorizeAnswerToKey mengubah groups jawaban dari urutan klien ke urutan
// asli item (urutan kunci). Jawaban tanpa groups dikembalikan apa adanya.
// seed sama dengan seed sanitizePayload: attemptID + questionID.
func categorizeAnswerToKey(raw json.RawMessage, seed string) json.RawMessage {
	return remapGroups(raw, seed, true)
}

// categorizeAnswerToClient kebalikan categorizeAnswerToKey, untuk jawaban
// tersimpan yang dikirim kembali ke peserta.
func categorizeAnswerToClient(raw json.RawMessage, seed string) json.RawMessage {
	return remapGroups(raw, seed, false)
}

func remapGroups(raw json.RawMessage, seed string, toKey bool) json.RawMessage {
	if !categorizeShuffle || !bytes.Contains(raw, []byte(`"groups"`)) {
		return raw
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return raw
	}
	var groups []string
	if json.Unmarshal(obj["groups"], &groups) != nil || len(groups) < 2 {
		return raw
	}
	out := make([]string, len(groups))
	for i, src := range categorizeOrder(seed, len(groups)) {
		if toKey {
			out[src] = groups[i]
		} else {
			out[i] = groups[src]
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	obj["groups"] = b
	res, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return res
}

var adminMediaURL = regexp.MustCompile(`/(?:adm|dapur)/media/([0-9a-fA-F-]{36})/file`)

// pesertaMediaURLs mengganti URL media admin di HTML soal dengan URL media
// peserta agar gambar sisipan editor tampil tanpa sesi admin.
func pesertaMediaURLs(html string) string {
	return adminMediaURL.ReplaceAllString(html, "/api/peserta/media/$1")
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return in
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func seededRand(seed string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	return rand.New(rand.NewSource(int64(h.Sum64()))) //nolint:gosec // acak tampilan, bukan kriptografi
}

func seededShuffle(n int, seed string, swap func(i, j int)) {
	seededRand(seed).Shuffle(n, swap)
}
