package question

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxRubricText adalah panjang maksimum pedoman penilaian (karakter).
const MaxRubricText = 5000

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func (p Payload) validate(t Type) error {
	switch t {
	case TypeSingleChoice, TypeListening:
		return p.validateChoice()
	case TypeEssay, TypeAgreeDisagree:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if t == TypeAgreeDisagree && len(p.Statements) == 0 {
			return invalid("minimal satu argumen wajib diisi")
		}
		return nil
	case TypeMultipleChoice:
		if err := p.validateChoice(); err != nil {
			return err
		}
		if len(p.Options) < 2 {
			return invalid("pilihan ganda kompleks butuh minimal 2 opsi")
		}
		return nil
	case TypeMatching, TypeMatchingMany:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if len(p.Pairs) < 2 {
			return invalid("menjodohkan butuh minimal 2 pasangan")
		}
		return p.validateLefts()
	case TypeShortAnswer:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		return nil
	case TypeOrdering:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if len(p.Items) < 2 {
			return invalid("mengurutkan butuh minimal 2 item")
		}
		return nil
	case TypeTrueFalseMulti:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if len(p.Statements) == 0 {
			return invalid("minimal satu pernyataan wajib diisi")
		}
		return nil
	case TypeMatrixText, TypeMatrixCheck:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if len(p.Columns) == 0 {
			return invalid("kolom tabel wajib diisi")
		}
		if len(p.Rows) == 0 {
			return invalid("baris tabel wajib diisi")
		}
		for i, r := range p.Rows {
			if len(r.Cells) != len(p.Columns) {
				return invalid("baris %d harus punya %d sel", i+1, len(p.Columns))
			}
		}
		return nil
	case TypeCategorize:
		if strings.TrimSpace(p.Text) == "" {
			return invalid("teks soal wajib diisi")
		}
		if len(p.Categories) < 2 {
			return invalid("mengelompokkan butuh minimal 2 kategori")
		}
		for i, c := range p.Categories {
			if strings.TrimSpace(c.Name) == "" {
				return invalid("nama kategori %d kosong", i+1)
			}
			if len(c.Items) == 0 {
				return invalid("kategori %q belum punya item", c.Name)
			}
		}
		return nil
	case TypeCloze:
		if strings.TrimSpace(p.ClozeText) == "" {
			return invalid("teks rumpang wajib diisi")
		}
		if len(p.Blanks) == 0 {
			return invalid("minimal satu titik kosong wajib diisi")
		}
		return nil
	case TypeImageLabel:
		if strings.TrimSpace(p.ImageID) == "" {
			return invalid("gambar wajib diunggah")
		}
		if len(p.Labels) == 0 {
			return invalid("minimal satu titik label wajib diisi")
		}
		return nil
	}
	return invalid("tipe soal %d tidak dikenal", t)
}

// validateLefts menolak sisi kiri yang sama: jawaban disimpan per sisi kiri,
// jadi pasangan kembar tidak bisa dijawab.
func (p Payload) validateLefts() error {
	seen := make(map[string]int, len(p.Pairs))
	for i, pr := range p.Pairs {
		left := strings.TrimSpace(pr.Left)
		if j, ok := seen[left]; ok {
			return invalid("sisi kiri pasangan %d sama dengan pasangan %d; setiap sisi kiri harus berbeda", i+1, j)
		}
		seen[left] = i + 1
	}
	return nil
}

func (p Payload) validateChoice() error {
	if strings.TrimSpace(p.Text) == "" {
		return invalid("teks soal wajib diisi")
	}
	if len(p.Options) < 2 {
		return invalid("butuh minimal 2 opsi jawaban")
	}
	seen := make(map[string]bool, len(p.Options))
	for i, o := range p.Options {
		if strings.TrimSpace(o.Key) == "" {
			return invalid("opsi %d belum punya kunci", i+1)
		}
		if seen[o.Key] {
			return invalid("kunci opsi %q duplikat", o.Key)
		}
		seen[o.Key] = true
		if strings.TrimSpace(o.Text) == "" && strings.TrimSpace(o.MediaID) == "" {
			return invalid("opsi %q kosong", o.Key)
		}
	}
	// Listening tanpa audio boleh disimpan (mis. hasil impor Word); soal
	// ditandai belum lengkap dan diblok di cek kesiapan jadwal. Lihat Incomplete.
	return nil
}

// Incomplete mengembalikan bagian soal yang masih harus dilengkapi di
// editor sebelum soal dipakai ujian. Kosong berarti soal lengkap.
func (q Question) Incomplete() []string {
	var out []string
	switch q.Type {
	case TypeListening:
		if strings.TrimSpace(q.Payload.AudioID) == "" {
			out = append(out, "audio belum diunggah")
		}
	case TypeImageLabel:
		for _, l := range q.Payload.Labels {
			if l.X == 0 && l.Y == 0 {
				out = append(out, "posisi titik label belum diatur")
				break
			}
		}
	}
	return out
}

func (k AnswerKey) validate(t Type, p Payload) error {
	switch t {
	case TypeSingleChoice, TypeListening:
		if strings.TrimSpace(k.Choice) == "" {
			return invalid("kunci jawaban wajib dipilih")
		}
		if !hasOption(p.Options, k.Choice) {
			return invalid("kunci %q tidak ada pada opsi", k.Choice)
		}
		return nil
	case TypeEssay, TypeAgreeDisagree:
		if utf8.RuneCountInString(k.Rubric) > MaxRubricText {
			return invalid("pedoman penilaian maksimal %d karakter", MaxRubricText)
		}
		return nil
	case TypeMultipleChoice:
		if len(k.Choices) == 0 {
			return invalid("minimal satu kunci jawaban wajib dipilih")
		}
		for _, c := range k.Choices {
			if !hasOption(p.Options, c) {
				return invalid("kunci %q tidak ada pada opsi", c)
			}
		}
		return nil
	case TypeMatching, TypeMatchingMany:
		if len(k.Pairs) == 0 {
			return invalid("kunci pasangan wajib diisi")
		}
		if len(k.Pairs) != len(p.Pairs) {
			return invalid("jumlah kunci pasangan (%d) harus sama dengan pasangan soal (%d)", len(k.Pairs), len(p.Pairs))
		}
		return nil
	case TypeShortAnswer:
		if len(k.Texts) == 0 {
			return invalid("minimal satu kunci teks wajib diisi")
		}
		for _, s := range k.Texts {
			if strings.TrimSpace(s) == "" {
				return invalid("kunci teks tidak boleh kosong")
			}
		}
		return nil
	case TypeOrdering:
		if len(k.Order) != len(p.Items) {
			return invalid("jumlah kunci urutan (%d) harus sama dengan jumlah item (%d)", len(k.Order), len(p.Items))
		}
		return nil
	case TypeTrueFalseMulti:
		if len(k.Booleans) != len(p.Statements) {
			return invalid("jumlah kunci benar/salah (%d) harus sama dengan jumlah pernyataan (%d)", len(k.Booleans), len(p.Statements))
		}
		return nil
	case TypeMatrixText:
		want := len(p.Rows) * len(p.Columns)
		if len(k.Cells) != want {
			return invalid("jumlah kunci sel (%d) harus %d", len(k.Cells), want)
		}
		return nil
	case TypeMatrixCheck:
		want := len(p.Rows) * len(p.Columns)
		if len(k.Checks) != want {
			return invalid("jumlah kunci centang (%d) harus %d", len(k.Checks), want)
		}
		return nil
	case TypeCategorize:
		total := 0
		for _, c := range p.Categories {
			total += len(c.Items)
		}
		if len(k.Groups) != total {
			return invalid("jumlah kunci kelompok (%d) harus %d", len(k.Groups), total)
		}
		return nil
	case TypeCloze:
		if len(k.Blanks) != len(p.Blanks) {
			return invalid("jumlah kunci blank (%d) harus %d", len(k.Blanks), len(p.Blanks))
		}
		return nil
	case TypeImageLabel:
		if len(k.Labels) != len(p.Labels) {
			return invalid("jumlah kunci label (%d) harus %d", len(k.Labels), len(p.Labels))
		}
		return nil
	}
	return invalid("tipe soal %d tidak dikenal", t)
}

func hasOption(opts []Option, key string) bool {
	for _, o := range opts {
		if o.Key == key {
			return true
		}
	}
	return false
}
