package question

import (
	"strings"
)

// Answer adalah jawaban peserta untuk satu soal.
type Answer struct {
	// Choice untuk tipe 1, 3, 15.
	Choice string `json:"choice,omitempty"`
	// Choices untuk tipe 4.
	Choices []string `json:"choices,omitempty"`
	// Text untuk tipe 2, 6, 9.
	Text string `json:"text,omitempty"`
	// Pairs untuk tipe 5, 10.
	Pairs []Pair `json:"pairs,omitempty"`
	// Order untuk tipe 7.
	Order []string `json:"order,omitempty"`
	// Booleans untuk tipe 8.
	Booleans []bool `json:"booleans,omitempty"`
	// BooleansSet menandai elemen Booleans yang benar-benar dijawab
	// (diisi DecodeAnswer). Nil berarti semua elemen dianggap dijawab.
	BooleansSet []bool `json:"-"`
	// Cells untuk tipe 11.
	Cells []string `json:"cells,omitempty"`
	// Checks untuk tipe 12.
	Checks []bool `json:"checks,omitempty"`
	// Groups untuk tipe 13.
	Groups []string `json:"groups,omitempty"`
	// Blanks untuk tipe 14.
	Blanks []string `json:"blanks,omitempty"`
	// Labels untuk tipe 16.
	Labels []string `json:"labels,omitempty"`
	// Images adalah id media gambar lampiran jawaban uraian (tidak dinilai otomatis).
	Images []string `json:"images,omitempty"`
}

// Result adalah hasil penilaian satu soal.
type Result struct {
	// Correct adalah jumlah sub-jawaban benar.
	Correct int
	// Total adalah jumlah sub-jawaban yang dinilai.
	Total int
	// Score adalah poin yang diperoleh.
	Score float64
	// Blank menandai jawaban kosong (tidak dihitung salah).
	Blank bool
	// Manual menandai soal yang harus dinilai korektor.
	Manual bool
}

// Scorer menilai jawaban peserta terhadap kunci.
type Scorer struct {
	// Point adalah poin maksimum soal.
	Point float64
	// WrongPoint adalah poin bila salah mutlak (biasanya negatif atau 0).
	WrongPoint float64
}

// Score menilai satu jawaban.
//
// Aturan (PLAN.md §1.4):
//   - absolute_eval: semua sub-jawaban benar → Point, selain itu WrongPoint.
//   - selain itu: Point × benar/total.
//   - jawaban kosong tidak dianggap salah: skor 0 tanpa WrongPoint.
//   - tipe manual (2, 9) mengembalikan Manual=true dan skor 0.
func (s Scorer) Score(q Question, a Answer) Result {
	if q.Type.IsManual() {
		return Result{Manual: true}
	}
	if a.isBlank(q.Type) {
		return Result{Blank: true}
	}
	correct, total := compare(q, a)
	res := Result{Correct: correct, Total: total}
	if total == 0 {
		return res
	}
	if q.AbsoluteEval {
		if correct == total {
			res.Score = s.Point
		} else {
			res.Score = s.WrongPoint
		}
		return res
	}
	res.Score = s.Point * float64(correct) / float64(total)
	return res
}

func (a Answer) isBlank(t Type) bool {
	switch t {
	case TypeSingleChoice, TypeListening, TypeImageChoice:
		return strings.TrimSpace(a.Choice) == ""
	case TypeMultipleChoice:
		return len(a.Choices) == 0
	case TypeShortAnswer:
		return strings.TrimSpace(a.Text) == ""
	case TypeMatching, TypeMatchingMany:
		return len(a.Pairs) == 0
	case TypeOrdering:
		return len(a.Order) == 0
	case TypeTrueFalseMulti:
		if a.BooleansSet != nil {
			for _, set := range a.BooleansSet {
				if set {
					return false
				}
			}
			return true
		}
		return len(a.Booleans) == 0
	case TypeMatrixText:
		return len(a.Cells) == 0
	case TypeMatrixCheck:
		return len(a.Checks) == 0
	case TypeCategorize:
		return len(a.Groups) == 0
	case TypeCloze:
		return len(a.Blanks) == 0
	case TypeImageLabel:
		return len(a.Labels) == 0
	}
	return false
}

func compare(q Question, a Answer) (correct, total int) {
	switch q.Type {
	case TypeSingleChoice, TypeListening, TypeImageChoice:
		return boolInt(a.Choice == q.AnswerKey.Choice), 1
	case TypeMultipleChoice:
		return compareSet(q.AnswerKey.Choices, a.Choices), len(q.AnswerKey.Choices)
	case TypeShortAnswer:
		return compareTexts(q.AnswerKey.Texts, a.Text, q.CaseSensitive), 1
	case TypeMatching, TypeMatchingMany:
		return comparePairs(q.AnswerKey.Pairs, a.Pairs), len(q.AnswerKey.Pairs)
	case TypeOrdering:
		return compareOrder(q.AnswerKey.Order, a.Order), len(q.AnswerKey.Order)
	case TypeTrueFalseMulti:
		return compareBoolsSet(q.AnswerKey.Booleans, a.Booleans, a.BooleansSet), len(q.AnswerKey.Booleans)
	case TypeMatrixText:
		return compareCells(q.AnswerKey.Cells, a.Cells, q.CaseSensitive), len(q.AnswerKey.Cells)
	case TypeMatrixCheck:
		return compareBools(q.AnswerKey.Checks, a.Checks), len(q.AnswerKey.Checks)
	case TypeCategorize:
		return compareStrings(q.AnswerKey.Groups, a.Groups), len(q.AnswerKey.Groups)
	case TypeCloze:
		return compareCells(q.AnswerKey.Blanks, a.Blanks, q.CaseSensitive), len(q.AnswerKey.Blanks)
	case TypeImageLabel:
		return compareStrings(q.AnswerKey.Labels, a.Labels), len(q.AnswerKey.Labels)
	}
	return 0, 0
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// compareSet menghitung irisan himpunan (tanpa memperhatikan urutan).
func compareSet(key, ans []string) int {
	want := make(map[string]bool, len(key))
	for _, k := range key {
		want[k] = true
	}
	n := 0
	seen := make(map[string]bool, len(ans))
	for _, a := range ans {
		if want[a] && !seen[a] {
			seen[a] = true
			n++
		}
	}
	return n
}

// compareTexts mencocokkan teks dengan salah satu kunci.
func compareTexts(keys []string, ans string, caseSensitive bool) int {
	got := strings.TrimSpace(ans)
	for _, k := range keys {
		if equalText(k, got, caseSensitive) {
			return 1
		}
	}
	return 0
}

func equalText(a, b string, caseSensitive bool) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if caseSensitive {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// comparePairs menghitung pasangan yang tepat (kiri→kanan).
func comparePairs(key, ans []Pair) int {
	want := make(map[string]string, len(key))
	for _, p := range key {
		want[p.Left] = p.Right
	}
	n := 0
	for _, p := range ans {
		if r, ok := want[p.Left]; ok && r == p.Right {
			n++
		}
	}
	return n
}

// compareOrder menghitung posisi yang tepat.
func compareOrder(key, ans []string) int {
	n := 0
	for i := 0; i < len(key) && i < len(ans); i++ {
		if key[i] == ans[i] {
			n++
		}
	}
	return n
}

func compareBools(key, ans []bool) int {
	n := 0
	for i := 0; i < len(key) && i < len(ans); i++ {
		if key[i] == ans[i] {
			n++
		}
	}
	return n
}

// compareBoolsSet seperti compareBools, tetapi elemen yang tidak dijawab
// (set[i] == false) tidak dihitung benar.
func compareBoolsSet(key, ans, set []bool) int {
	if set == nil {
		return compareBools(key, ans)
	}
	n := 0
	for i := 0; i < len(key) && i < len(ans) && i < len(set); i++ {
		if set[i] && key[i] == ans[i] {
			n++
		}
	}
	return n
}

func compareCells(key, ans []string, caseSensitive bool) int {
	n := 0
	for i := 0; i < len(key) && i < len(ans); i++ {
		if equalText(key[i], ans[i], caseSensitive) {
			n++
		}
	}
	return n
}

func compareStrings(key, ans []string) int {
	n := 0
	for i := 0; i < len(key) && i < len(ans); i++ {
		if key[i] == ans[i] {
			n++
		}
	}
	return n
}
