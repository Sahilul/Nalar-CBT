// Package question mendefinisikan tipe soal Nalar CBT beserta struktur
// payload, kunci jawaban, dan validator per tipe.
//
// Payload dan kunci jawaban disimpan sebagai JSONB bertipe di kolom
// questions.payload dan questions.answer_key. Setiap tipe memiliki struct Go
// sendiri yang divalidasi sebelum disimpan.
package question

import (
	"encoding/json"
	"errors"
	"fmt"
	"nalar/internal/paths"
	"strings"

	"github.com/google/uuid"
)

// Type adalah kode tipe soal 1..16 sesuai PLAN.md §1.4.
type Type int16

// Daftar tipe soal.
const (
	TypeSingleChoice   Type = 1  // Pilihan ganda
	TypeEssay          Type = 2  // Uraian / Esai
	TypeListening      Type = 3  // Listening
	TypeMultipleChoice Type = 4  // Pilihan ganda kompleks
	TypeMatching       Type = 5  // Menjodohkan (1-1)
	TypeShortAnswer    Type = 6  // Isian singkat
	TypeOrdering       Type = 7  // Mengurutkan
	TypeTrueFalseMulti Type = 8  // Benar/Salah
	TypeAgreeDisagree  Type = 9  // Setuju/Tidak
	TypeMatchingMany   Type = 10 // Menjodohkan -> banyak (1-X)
	TypeMatrixText     Type = 11 // Table matrix input text
	TypeMatrixCheck    Type = 12 // Table matrix checkbox
	TypeCategorize     Type = 13 // Mengelompokkan
	TypeCloze          Type = 14 // Put blank space
	// Kode 15 (pilihan ganda citra) dihapus 2026-12-03 dan digabung ke PG;
	// lihat LegacyType dan docs/spec/import-word.md §5.
	TypeImageLabel Type = 16 // Image labeling
)

// ErrInvalid menandai payload/kunci jawaban yang tidak valid.
var ErrInvalid = errors.New("soal tidak valid")

// Info adalah metadata statis sebuah tipe soal.
type Info struct {
	Type     Type
	Code     string // kode import (PG, ESY, ...)
	Slug     string // nama enum baru
	Name     string // nama di UI
	Manual   bool   // dinilai manual oleh korektor
	HasAudio bool   // membutuhkan media audio
}

var infos = map[Type]Info{
	TypeSingleChoice:   {TypeSingleChoice, "PG", "single_choice", "Pilihan ganda", false, false},
	TypeEssay:          {TypeEssay, "ESY", "essay", "Uraian", true, false},
	TypeListening:      {TypeListening, "", "listening", "Listening", false, true},
	TypeMultipleChoice: {TypeMultipleChoice, "PGX", "multiple_choice", "Pilihan ganda kompleks", false, false},
	TypeMatching:       {TypeMatching, "JD", "matching", "Menjodohkan", false, false},
	TypeShortAnswer:    {TypeShortAnswer, "SKT", "short_answer", "Isian singkat", false, false},
	TypeOrdering:       {TypeOrdering, "URT", "ordering", "Mengurutkan", false, false},
	TypeTrueFalseMulti: {TypeTrueFalseMulti, "BNR", "true_false_multi", "Benar/Salah", false, false},
	TypeAgreeDisagree:  {TypeAgreeDisagree, "STJ", "agree_disagree", "Setuju/Tidak", true, false},
	TypeMatchingMany:   {TypeMatchingMany, "JDX", "matching_many", "Menjodohkan banyak", false, false},
	TypeMatrixText:     {TypeMatrixText, "", "matrix_text", "Matriks teks", false, false},
	TypeMatrixCheck:    {TypeMatrixCheck, "", "matrix_check", "Matriks centang", false, false},
	TypeCategorize:     {TypeCategorize, "", "categorize", "Mengelompokkan", false, false},
	TypeCloze:          {TypeCloze, "", "cloze", "Isi rumpang", false, false},
	TypeImageLabel:     {TypeImageLabel, "", "image_label", "Label gambar", false, false},
}

// legacyImageChoice adalah kode tipe pilihan ganda citra yang sudah dihapus.
const legacyImageChoice Type = 15

// AllTypes mengembalikan tipe soal yang berlaku, urut kode.
func AllTypes() []Type {
	out := make([]Type, 0, len(infos))
	for t := TypeSingleChoice; t <= TypeImageLabel; t++ {
		if t.Valid() {
			out = append(out, t)
		}
	}
	return out
}

// LegacyType memetakan kode tipe lama ke tipe yang berlaku: 15 (pilihan
// ganda citra) menjadi pilihan ganda. Dipakai importer dan data lama.
func LegacyType(t Type) Type {
	if t == legacyImageChoice {
		return TypeSingleChoice
	}
	return t
}

// UpgradeLegacyPayload mengubah soal bertipe lama ke tipe yang berlaku.
// Pilihan ganda citra (15) menjadi PG dengan gambar opsi dipindah ke teks
// opsi, sama dengan migrasi 0024. Tipe lain dikembalikan apa adanya.
func UpgradeLegacyPayload(t Type, payload json.RawMessage) (Type, json.RawMessage, error) {
	if t != legacyImageChoice {
		return t, payload, nil
	}
	var p Payload
	if err := json.Unmarshal(payload, &p); err != nil {
		return 0, nil, fmt.Errorf("payload pilihan ganda citra: %w", err)
	}
	for i := range p.Options {
		p.Options[i].Text += ImageHTML(p.Options[i].MediaID)
		p.Options[i].MediaID = ""
	}
	out, err := json.Marshal(p)
	if err != nil {
		return 0, nil, err
	}
	return TypeSingleChoice, out, nil
}

// ImageHTML adalah tag gambar Media untuk disisipkan di teks soal atau opsi,
// sama dengan yang disisipkan editor. Opsi bergambar ditulis begini (bukan
// lewat Option.MediaID) supaya bisa disunting di editor PG/PGX. ID yang
// bukan UUID diabaikan supaya tidak bisa menyisipkan atribut/tag.
func ImageHTML(mediaID string) string {
	u, err := uuid.Parse(strings.TrimSpace(mediaID))
	if err != nil {
		return ""
	}
	id := u.String()
	return `<img src="` + paths.Admin + `/media/` + id + `/file" alt="" data-media-id="` + id + `">`
}

// Valid melaporkan apakah t adalah tipe soal yang berlaku.
func (t Type) Valid() bool {
	_, ok := infos[t]
	return ok
}

// Info mengembalikan metadata tipe.
func (t Type) Info() Info {
	if i, ok := infos[t]; ok {
		return i
	}
	return Info{Type: t, Name: "Tidak dikenal"}
}

// String mengembalikan nama tipe.
func (t Type) String() string { return t.Info().Name }

// IsManual melaporkan apakah tipe dinilai manual.
func (t Type) IsManual() bool { return t.Info().Manual }

// FromCode mencari tipe dari kode import (PG, ESY, ...).
func FromCode(code string) (Type, bool) {
	for _, i := range infos {
		if i.Code != "" && i.Code == code {
			return i.Type, true
		}
	}
	return 0, false
}

// FromSlug mencari tipe dari nama enum baru.
func FromSlug(slug string) (Type, bool) {
	for _, i := range infos {
		if i.Slug == slug {
			return i.Type, true
		}
	}
	return 0, false
}

// Option adalah satu opsi jawaban.
type Option struct {
	Key     string `json:"key"`
	Text    string `json:"text"`
	MediaID string `json:"media_id,omitempty"`
	Correct bool   `json:"correct,omitempty"`
}

// Pair adalah pasangan kiri-kanan untuk tipe menjodohkan.
type Pair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// Statement adalah pernyataan untuk tipe Benar/Salah dan Setuju/Tidak.
type Statement struct {
	Text string `json:"text"`
	Key  string `json:"key,omitempty"`
}

// MatrixRow adalah baris tabel untuk tipe matrix.
type MatrixRow struct {
	Label string   `json:"label"`
	Cells []string `json:"cells"`
}

// Category adalah kelompok untuk tipe mengelompokkan.
type Category struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

// Blank adalah satu titik kosong pada tipe cloze.
type Blank struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// LabelPoint adalah titik label pada gambar untuk tipe image_label.
type LabelPoint struct {
	Key string  `json:"key"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
}

// Payload adalah struktur soal per tipe. Hanya field yang relevan dengan tipe
// yang diisi; field lain dibiarkan kosong.
type Payload struct {
	// Umum
	Text      string `json:"text,omitempty"`
	MediaID   string `json:"media_id,omitempty"`
	AudioID   string `json:"audio_id,omitempty"`
	MaxPlay   int    `json:"max_play,omitempty"`
	Layout    string `json:"layout,omitempty"`
	ImageID   string `json:"image_id,omitempty"`
	ClozeText string `json:"cloze_text,omitempty"`

	// Tipe berbasis opsi (1, 3, 4, 15)
	Options []Option `json:"options,omitempty"`

	// Tipe 5, 10
	Pairs []Pair `json:"pairs,omitempty"`
	// Distractors adalah opsi kanan tanpa pasangan (tipe 10).
	Distractors []string `json:"distractors,omitempty"`

	// Tipe 7
	Items []string `json:"items,omitempty"`

	// Tipe 8, 9
	Statements []Statement `json:"statements,omitempty"`

	// Tipe 11, 12
	Columns []string    `json:"columns,omitempty"`
	Rows    []MatrixRow `json:"rows,omitempty"`

	// Tipe 13
	Categories []Category `json:"categories,omitempty"`

	// Tipe 14
	Blanks []Blank `json:"blanks,omitempty"`

	// Tipe 16
	Labels []LabelPoint `json:"labels,omitempty"`
}

// AnswerKey adalah kunci jawaban per tipe.
type AnswerKey struct {
	// Tipe 1, 3, 15: kunci opsi tunggal.
	Choice string `json:"choice,omitempty"`
	// Tipe 4: daftar opsi benar.
	Choices []string `json:"choices,omitempty"`
	// Tipe 2, 9: jawaban rujukan untuk korektor.
	Reference string `json:"reference,omitempty"`
	// Tipe 2, 9: pedoman penilaian (opsional), dipakai korektor dan Koreksi AI.
	Rubric string `json:"rubric,omitempty"`
	// Tipe 5, 10: pasangan benar.
	Pairs []Pair `json:"pairs,omitempty"`
	// Tipe 6: daftar kunci teks yang diterima.
	Texts []string `json:"texts,omitempty"`
	// Tipe 7: urutan benar (indeks atau teks item).
	Order []string `json:"order,omitempty"`
	// Tipe 8: benar/salah per pernyataan.
	Booleans []bool `json:"booleans,omitempty"`
	// Tipe 11: teks benar per sel (baris x kolom, urut baris).
	Cells []string `json:"cells,omitempty"`
	// Tipe 12: centang benar per sel (baris x kolom, urut baris).
	Checks []bool `json:"checks,omitempty"`
	// Tipe 13: kategori benar per item.
	Groups []string `json:"groups,omitempty"`
	// Tipe 14: teks benar per blank.
	Blanks []string `json:"blanks,omitempty"`
	// Tipe 16: label benar per titik.
	Labels []string `json:"labels,omitempty"`
}

// Question adalah satu soal lengkap.
type Question struct {
	Type          Type      `json:"type"`
	Payload       Payload   `json:"payload"`
	AnswerKey     AnswerKey `json:"answer_key"`
	AbsoluteEval  bool      `json:"absolute_eval"`
	CaseSensitive bool      `json:"case_sensitive"`
}

// Validate memeriksa tipe, payload, dan kunci jawaban.
func (q Question) Validate() error {
	if !q.Type.Valid() {
		return fmt.Errorf("%w: tipe soal %d tidak dikenal", ErrInvalid, q.Type)
	}
	if err := q.Payload.validate(q.Type); err != nil {
		return err
	}
	return q.AnswerKey.validate(q.Type, q.Payload)
}

// MarshalPayload mengubah payload menjadi JSON.
func (q Question) MarshalPayload() ([]byte, error) { return json.Marshal(q.Payload) }

// MarshalAnswerKey mengubah kunci jawaban menjadi JSON.
func (q Question) MarshalAnswerKey() ([]byte, error) { return json.Marshal(q.AnswerKey) }

// Parse membangun Question dari JSON payload dan answer_key.
func Parse(t Type, payloadJSON, answerKeyJSON []byte) (Question, error) {
	q := Question{Type: t}
	if len(payloadJSON) > 0 {
		if err := json.Unmarshal(payloadJSON, &q.Payload); err != nil {
			return q, fmt.Errorf("%w: payload bukan JSON valid", ErrInvalid)
		}
	}
	if len(answerKeyJSON) > 0 {
		if err := json.Unmarshal(answerKeyJSON, &q.AnswerKey); err != nil {
			return q, fmt.Errorf("%w: kunci jawaban bukan JSON valid", ErrInvalid)
		}
	}
	return q, q.Validate()
}
