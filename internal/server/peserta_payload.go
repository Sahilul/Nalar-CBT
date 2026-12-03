package server

import (
	"encoding/json"
	"hash/fnv"
	"math/rand"
	"regexp"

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
	rng := seededRand(seed)
	shuffle := func(s []string) {
		rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
	}
	out := clientPayload{
		Text: pesertaMediaURLs(richtext.Normalize(p.Text)), MediaID: p.MediaID, AudioID: p.AudioID, MaxPlay: p.MaxPlay,
		Layout: p.Layout, ImageID: p.ImageID, ClozeText: p.ClozeText,
		Columns: p.Columns, BlankCount: len(p.Blanks),
	}
	for _, o := range p.Options {
		out.Options = append(out.Options, clientOption{Key: o.Key, Text: pesertaMediaURLs(richtext.Normalize(o.Text)), MediaID: o.MediaID})
	}
	if shuffleOpt {
		rng.Shuffle(len(out.Options), func(i, j int) { out.Options[i], out.Options[j] = out.Options[j], out.Options[i] })
	}
	for _, pr := range p.Pairs {
		out.Lefts = append(out.Lefts, pr.Left)
		out.Rights = append(out.Rights, pr.Right)
	}
	out.Rights = append(out.Rights, p.Distractors...)
	out.Rights = uniqueStrings(out.Rights)
	shuffle(out.Rights)
	if len(p.Items) > 0 {
		out.Items = append([]string(nil), p.Items...)
		shuffle(out.Items)
	}
	for _, s := range p.Statements {
		out.Statements = append(out.Statements, richtext.Normalize(s.Text))
	}
	for _, r := range p.Rows {
		out.Rows = append(out.Rows, r.Label)
	}
	for _, c := range p.Categories {
		out.Categories = append(out.Categories, c.Name)
	}
	// Item kelompok dikirim dalam urutan asli karena jawaban groups[i] mengikuti
	// indeks item; klien mengacak urutan tampil saja.
	if len(p.Categories) > 0 {
		out.Items = nil
		for _, c := range p.Categories {
			out.Items = append(out.Items, c.Items...)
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
