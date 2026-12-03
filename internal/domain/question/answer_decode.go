package question

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Batas ukuran jawaban peserta.
const (
	// MaxAnswerBytes adalah ukuran JSON jawaban maksimum.
	MaxAnswerBytes = 48 << 10
	// MaxAnswerText adalah total karakter teks maksimum dalam satu jawaban.
	MaxAnswerText = 20000
	// MaxAnswerItems adalah jumlah elemen maksimum per daftar.
	MaxAnswerItems = 200
)

// ErrBadAnswer dikembalikan bila bentuk jawaban tidak valid.
var ErrBadAnswer = errors.New("jawaban tidak valid")

// rawAnswer sama dengan Answer, tetapi Booleans menerima null untuk
// pernyataan yang belum dijawab.
type rawAnswer struct {
	Choice   string   `json:"choice"`
	Choices  []string `json:"choices"`
	Text     string   `json:"text"`
	Pairs    []Pair   `json:"pairs"`
	Order    []string `json:"order"`
	Booleans []*bool  `json:"booleans"`
	Cells    []string `json:"cells"`
	Checks   []bool   `json:"checks"`
	Groups   []string `json:"groups"`
	Blanks   []string `json:"blanks"`
	Labels   []string `json:"labels"`
	Images   []string `json:"images"`
}

// DecodeAnswer mengurai dan memvalidasi jawaban peserta. JSON harus berupa
// objek (atau null/kosong untuk jawaban kosong), tanpa kunci asing, dan
// tidak melebihi batas ukuran. Elemen booleans yang null dianggap belum
// dijawab.
func DecodeAnswer(raw json.RawMessage) (Answer, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return Answer{}, nil
	}
	if len(raw) > MaxAnswerBytes {
		return Answer{}, fmt.Errorf("%w: jawaban terlalu besar", ErrBadAnswer)
	}
	if raw[0] != '{' {
		return Answer{}, fmt.Errorf("%w: jawaban harus berupa objek", ErrBadAnswer)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var r rawAnswer
	if err := dec.Decode(&r); err != nil {
		return Answer{}, fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	if dec.More() {
		return Answer{}, fmt.Errorf("%w: data berlebih", ErrBadAnswer)
	}
	a := Answer{
		Choice: r.Choice, Choices: r.Choices, Text: r.Text, Pairs: r.Pairs,
		Order: r.Order, Cells: r.Cells, Checks: r.Checks, Groups: r.Groups,
		Blanks: r.Blanks, Labels: r.Labels, Images: r.Images,
	}
	if len(r.Booleans) > 0 {
		a.Booleans = make([]bool, len(r.Booleans))
		a.BooleansSet = make([]bool, len(r.Booleans))
		for i, b := range r.Booleans {
			if b != nil {
				a.Booleans[i] = *b
				a.BooleansSet[i] = true
			}
		}
	}
	if err := a.checkLimits(); err != nil {
		return Answer{}, err
	}
	return a, nil
}

func (a Answer) checkLimits() error {
	lists := [][]string{a.Choices, a.Order, a.Cells, a.Groups, a.Blanks, a.Labels, a.Images}
	n := utf8.RuneCountInString(a.Choice) + utf8.RuneCountInString(a.Text)
	for _, l := range lists {
		if len(l) > MaxAnswerItems {
			return fmt.Errorf("%w: terlalu banyak isian", ErrBadAnswer)
		}
		for _, s := range l {
			n += utf8.RuneCountInString(s)
		}
	}
	if len(a.Pairs) > MaxAnswerItems || len(a.Booleans) > MaxAnswerItems || len(a.Checks) > MaxAnswerItems {
		return fmt.Errorf("%w: terlalu banyak isian", ErrBadAnswer)
	}
	lefts := make(map[string]bool, len(a.Pairs))
	for _, p := range a.Pairs {
		if lefts[p.Left] {
			return fmt.Errorf("%w: sisi kiri pasangan ganda", ErrBadAnswer)
		}
		lefts[p.Left] = true
		n += utf8.RuneCountInString(p.Left) + utf8.RuneCountInString(p.Right)
	}
	if n > MaxAnswerText {
		return fmt.Errorf("%w: teks jawaban melebihi %d karakter", ErrBadAnswer, MaxAnswerText)
	}
	return nil
}
