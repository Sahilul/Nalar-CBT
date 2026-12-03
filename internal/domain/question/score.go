package question

import (
	"math"
	"regexp"
	"strconv"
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
//   - skor dibatasi ke rentang [min(WrongPoint, 0), Point].
func (s Scorer) Score(q Question, a Answer) Result {
	res := s.score(q, a)
	res.Score = s.clamp(res.Score)
	return res
}

func (s Scorer) clamp(v float64) float64 {
	lo, hi := math.Min(s.WrongPoint, 0), s.Point
	if hi < lo {
		hi = lo
	}
	if math.IsNaN(v) {
		return 0
	}
	return math.Min(math.Max(v, lo), hi)
}

func (s Scorer) score(q Question, a Answer) Result {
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
	case TypeSingleChoice, TypeListening:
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
		// Semua sel tidak dicentang (mis. dicentang lalu dibatalkan) = kosong.
		for _, c := range a.Checks {
			if c {
				return false
			}
		}
		return true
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
	case TypeSingleChoice, TypeListening:
		return boolInt(a.Choice == q.AnswerKey.Choice), 1
	case TypeMultipleChoice:
		return compareChoices(q.AnswerKey.Choices, a.Choices)
	case TypeShortAnswer:
		return compareTexts(q.AnswerKey.Texts, a.Text, q.CaseSensitive), 1
	case TypeMatching, TypeMatchingMany:
		return comparePairs(q.AnswerKey.Pairs, a.Pairs)
	case TypeOrdering:
		return compareOrder(q.AnswerKey.Order, a.Order), len(q.AnswerKey.Order)
	case TypeTrueFalseMulti:
		return compareBoolsSet(q.AnswerKey.Booleans, a.Booleans, a.BooleansSet), len(q.AnswerKey.Booleans)
	case TypeMatrixText:
		return compareCells(q.AnswerKey.Cells, a.Cells, q.CaseSensitive), len(q.AnswerKey.Cells)
	case TypeMatrixCheck:
		return compareCheckRows(q.AnswerKey.Checks, a.Checks, len(q.Payload.Columns))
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

// compareChoices menilai PG kompleks: benar dikurangi salah (minimal 0)
// dari jumlah kunci. Nilai penuh hanya bila pilihan sama persis dengan kunci,
// jadi mode mutlak otomatis menuntut kecocokan persis.
func compareChoices(key, ans []string) (correct, total int) {
	want := make(map[string]bool, len(key))
	for _, k := range key {
		want[k] = true
	}
	seen := make(map[string]bool, len(ans))
	right, wrong := 0, 0
	for _, a := range ans {
		if seen[a] {
			continue
		}
		seen[a] = true
		if want[a] {
			right++
		} else {
			wrong++
		}
	}
	return max(0, right-wrong), len(want)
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
	a, b = normText(a), normText(b)
	if x, ok := parseNumber(a); ok {
		if y, ok := parseNumber(b); ok {
			return x == y
		}
	}
	if caseSensitive {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// normText merapikan jawaban teks: NBSP dan spasi ganda jadi satu spasi,
// lalu tanda baca di akhir (. , ; : ! ?) dibuang.
func normText(s string) string {
	s = strings.Join(strings.FieldsFunc(s, isSpace), " ")
	if t := strings.TrimRight(s, ".,;:!?… "); t != "" {
		return t
	}
	return s
}

func isSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f', 0x85, 0xA0, 0x2007, 0x202F, 0xFEFF, 0x200B:
		return true
	}
	return r >= 0x2000 && r <= 0x200A || r == 0x3000 || r == 0x1680 || r == 0x2028 || r == 0x2029 || r == 0x205F
}

var numberRe = regexp.MustCompile(`^[+-]?([0-9]+([.,][0-9]+)?|[.,][0-9]+)$`)

// parseNumber membaca bilangan desimal dengan titik atau koma ("3,5" = 3.5).
func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(s, " ", "")
	if !numberRe.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	return v, err == nil
}

// comparePairs menghitung pasangan yang tepat (kiri→kanan). Tiap sisi kiri
// dinilai sekali (pasangan pertama) dan tiap pasangan kunci dihitung sekali,
// jadi mengirim semua kombinasi atau pasangan berulang tidak menaikkan nilai.
func comparePairs(key, ans []Pair) (correct, total int) {
	want := make(map[Pair]bool, len(key))
	for _, p := range key {
		want[p] = true
	}
	usedLeft := make(map[string]bool, len(ans))
	hit := make(map[Pair]bool, len(ans))
	for _, p := range ans {
		if usedLeft[p.Left] {
			continue
		}
		usedLeft[p.Left] = true
		if want[p] && !hit[p] {
			hit[p] = true
			correct++
		}
	}
	return correct, len(want)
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

// compareCheckRows menilai matriks centang per baris: baris benar bila sel
// yang dicentang sama persis dengan kunci baris itu. Total = jumlah baris.
// Bila jumlah kolom tidak diketahui, seluruh matriks dianggap satu baris.
func compareCheckRows(key, ans []bool, cols int) (correct, total int) {
	if len(key) == 0 {
		return 0, 0
	}
	if cols <= 0 || len(key)%cols != 0 {
		cols = len(key)
	}
	for start := 0; start < len(key); start += cols {
		ok := true
		for i := start; i < start+cols; i++ {
			got := i < len(ans) && ans[i]
			if got != key[i] {
				ok = false
				break
			}
		}
		if ok {
			correct++
		}
		total++
	}
	return correct, total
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
