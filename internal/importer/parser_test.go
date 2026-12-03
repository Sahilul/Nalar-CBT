package importer

import (
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

const mediaID = "2cd4af58-b9b1-4217-8e48-ee701c923bc3"

func parseOne(t *testing.T, text string) question.Question {
	t.Helper()
	res := Parse(text)
	if len(res.Errors) > 0 {
		t.Fatalf("tidak diharapkan error: %v", res.Errors)
	}
	if len(res.Questions) != 1 {
		t.Fatalf("soal = %d, ingin 1", len(res.Questions))
	}
	return res.Questions[0]
}

func TestParseSingleChoice(t *testing.T) {
	q := parseOne(t, `S: 1 PG
Ibu kota Indonesia adalah ...
A:) Jakarta
B:) Bandung
C:) Surabaya
D:) Medan
JAWAB: A`)
	if q.Type != question.TypeSingleChoice {
		t.Fatalf("tipe = %v", q.Type)
	}
	if len(q.Payload.Options) != 4 {
		t.Fatalf("opsi = %d, ingin 4", len(q.Payload.Options))
	}
	if q.AnswerKey.Choice != "A" {
		t.Fatalf("kunci = %q", q.AnswerKey.Choice)
	}
	if !strings.Contains(q.Payload.Text, "Ibu kota") {
		t.Fatalf("teks = %q", q.Payload.Text)
	}
}

func TestParseDefaultTypeIsSingleChoice(t *testing.T) {
	q := parseOne(t, `S: 1
Soal tanpa kode tipe.
A:) Satu
B:) Dua
JAWAB: B`)
	if q.Type != question.TypeSingleChoice {
		t.Fatalf("tipe = %v", q.Type)
	}
}

func TestParseMultipleChoice(t *testing.T) {
	q := parseOne(t, `S: 2 PGX
Manakah bilangan prima?
A:) 2
B:) 4
C:) 5
D:) 9
JAWAB: A,C`)
	if q.Type != question.TypeMultipleChoice {
		t.Fatalf("tipe = %v", q.Type)
	}
	if len(q.AnswerKey.Choices) != 2 || q.AnswerKey.Choices[0] != "A" || q.AnswerKey.Choices[1] != "C" {
		t.Fatalf("kunci = %v", q.AnswerKey.Choices)
	}
}

func TestParseEssay(t *testing.T) {
	q := parseOne(t, `S: 3 ESY
Jelaskan proses fotosintesis.
RUJUKAN: Mengubah cahaya menjadi energi kimia.`)
	if q.Type != question.TypeEssay {
		t.Fatalf("tipe = %v", q.Type)
	}
	if q.AnswerKey.Reference == "" {
		t.Fatal("rujukan kosong")
	}
}

func TestParseShortAnswer(t *testing.T) {
	q := parseOne(t, `S: 4 SKT
Lambang unsur natrium adalah ...
JAWAB:
Na
Natrium`)
	if len(q.AnswerKey.Texts) != 2 {
		t.Fatalf("kunci = %v", q.AnswerKey.Texts)
	}
}

func TestParseMatching(t *testing.T) {
	q := parseOne(t, `S: 5 JD
Jodohkan negara dengan ibu kotanya.
KIRI: Indonesia
KANAN: Jakarta
KIRI: Jepang
KANAN: Tokyo
JAWAB:
Indonesia = Jakarta
Jepang = Tokyo`)
	if len(q.Payload.Pairs) != 2 {
		t.Fatalf("pasangan = %d", len(q.Payload.Pairs))
	}
	if len(q.AnswerKey.Pairs) != 2 {
		t.Fatalf("kunci pasangan = %d", len(q.AnswerKey.Pairs))
	}
	if q.Payload.Pairs[0].Right != "Jakarta" {
		t.Fatalf("kanan = %q", q.Payload.Pairs[0].Right)
	}
}

func TestParseMatchingMany(t *testing.T) {
	q := parseOne(t, `S: 6 JDX
Jodohkan hewan dengan kelompoknya.
KIRI: Kucing
KANAN: Mamalia
KIRI: Elang
KANAN: Burung
PENCOH: Reptil
JAWAB:
Kucing = Mamalia
Elang = Burung`)
	if len(q.Payload.Distractors) != 1 || q.Payload.Distractors[0] != "Reptil" {
		t.Fatalf("pengecoh = %v", q.Payload.Distractors)
	}
}

func TestParseOrdering(t *testing.T) {
	q := parseOne(t, `S: 7 URT
Urutkan dari yang terkecil.
ITEM: 3
ITEM: 1
ITEM: 2
JAWAB:
1
2
3`)
	if len(q.Payload.Items) != 3 {
		t.Fatalf("item = %d", len(q.Payload.Items))
	}
	if len(q.AnswerKey.Order) != 3 || q.AnswerKey.Order[0] != "1" {
		t.Fatalf("urutan = %v", q.AnswerKey.Order)
	}
}

func TestParseTrueFalse(t *testing.T) {
	q := parseOne(t, `S: 8 BNR
Tentukan benar atau salah.
PERNYATAAN: Air membeku pada 0 derajat.
PERNYATAAN: Matahari mengelilingi bumi.
JAWAB:
B
S`)
	if len(q.AnswerKey.Booleans) != 2 {
		t.Fatalf("kunci = %v", q.AnswerKey.Booleans)
	}
	if !q.AnswerKey.Booleans[0] || q.AnswerKey.Booleans[1] {
		t.Fatalf("nilai = %v", q.AnswerKey.Booleans)
	}
}

func TestParseAgreeDisagree(t *testing.T) {
	q := parseOne(t, `S: 9 STJ
Setujukah kamu?
PERNYATAAN: Ujian nasional perlu dihapus.
RUJUKAN: Setuju karena ...`)
	if q.Type != question.TypeAgreeDisagree {
		t.Fatalf("tipe = %v", q.Type)
	}
	if len(q.Payload.Statements) != 1 {
		t.Fatalf("pernyataan = %d", len(q.Payload.Statements))
	}
}

func TestParseMatrixText(t *testing.T) {
	q := parseOne(t, `S: 10 MTX
Isi tabel berikut.
KOLOM: Nama
KOLOM: Lambang
BARIS: Natrium | Na | Na
BARIS: Kalium | K | K
JAWAB:
Na|Na
K|K`)
	if len(q.Payload.Columns) != 2 || len(q.Payload.Rows) != 2 {
		t.Fatalf("kolom=%d baris=%d", len(q.Payload.Columns), len(q.Payload.Rows))
	}
	if len(q.AnswerKey.Cells) != 4 {
		t.Fatalf("kunci sel = %v", q.AnswerKey.Cells)
	}
}

func TestParseMatrixCheck(t *testing.T) {
	q := parseOne(t, `S: 11 MCK
Centang sifat yang sesuai.
KOLOM: Logam
KOLOM: Nonlogam
BARIS: Besi | 1 | 0
BARIS: Oksigen | 0 | 1
JAWAB:
1|0
0|1`)
	if len(q.AnswerKey.Checks) != 4 {
		t.Fatalf("kunci centang = %v", q.AnswerKey.Checks)
	}
	if !q.AnswerKey.Checks[0] || q.AnswerKey.Checks[1] {
		t.Fatalf("nilai = %v", q.AnswerKey.Checks)
	}
}

func TestParseCategorize(t *testing.T) {
	q := parseOne(t, `S: 12 KLP
Kelompokkan makhluk hidup berikut.
KATEGORI: Hewan
ITEM: Kucing
ITEM: Anjing
KATEGORI: Tumbuhan
ITEM: Mawar
ITEM: Melati
JAWAB:
Hewan
Hewan
Tumbuhan
Tumbuhan`)
	if len(q.Payload.Categories) != 2 {
		t.Fatalf("kategori = %d", len(q.Payload.Categories))
	}
	if len(q.Payload.Categories[0].Items) != 2 {
		t.Fatalf("item kategori 1 = %v", q.Payload.Categories[0].Items)
	}
	if len(q.AnswerKey.Groups) != 4 {
		t.Fatalf("kunci kelompok = %v", q.AnswerKey.Groups)
	}
}

func TestParseCloze(t *testing.T) {
	q := parseOne(t, `S: 13 RPG
Lengkapi kalimat berikut.
RUMPANG: Ibu kota {{1}} adalah {{2}}.
BLANK: Indonesia
BLANK: Jakarta
JAWAB:
Indonesia
Jakarta`)
	if q.Payload.ClozeText == "" {
		t.Fatal("teks rumpang kosong")
	}
	if len(q.Payload.Blanks) != 2 || len(q.AnswerKey.Blanks) != 2 {
		t.Fatalf("blank=%d kunci=%d", len(q.Payload.Blanks), len(q.AnswerKey.Blanks))
	}
}

func TestParseImageChoice(t *testing.T) {
	q := parseOne(t, `S: 14 PGC
Manakah gambar sel hewan?
A:) Sel hewan
IMG: `+mediaID+`
B:) Sel tumbuhan
IMG: `+mediaID+`
JAWAB: A`)
	if len(q.Payload.Options) != 2 {
		t.Fatalf("opsi = %d", len(q.Payload.Options))
	}
	// PGC sudah digabung ke PG: gambar opsi jadi tag <img> di teks opsi.
	if q.Type != question.TypeSingleChoice {
		t.Fatalf("tipe = %v, ingin PG", q.Type)
	}
	if want := question.ImageHTML(mediaID); !strings.Contains(q.Payload.Options[0].Text, want) {
		t.Fatalf("teks opsi 1 = %q, ingin berisi %q", q.Payload.Options[0].Text, want)
	}
}

func TestParseImageLabel(t *testing.T) {
	q := parseOne(t, `S: 15 LBL
Beri label bagian mata.
IMG: `+mediaID+`
LABEL: kornea | 20 | 30
LABEL: pupil | 40 | 50
JAWAB:
kornea
pupil`)
	if q.Payload.ImageID != mediaID {
		t.Fatalf("gambar = %q", q.Payload.ImageID)
	}
	if len(q.Payload.Labels) != 2 || q.Payload.Labels[0].X != 20 {
		t.Fatalf("label = %v", q.Payload.Labels)
	}
}

func TestParseListening(t *testing.T) {
	res := Parse(`S: 16 LST
Dengarkan audio berikut.
AUDIO: ` + mediaID + `
PLAY: 2
A:) Opsi satu
B:) Opsi dua
JAWAB: B`)
	if len(res.Errors) > 0 || len(res.Questions) != 1 {
		t.Fatalf("galat=%v soal=%d", res.Errors, len(res.Questions))
	}
	if q := res.Questions[0]; q.Payload.AudioID != mediaID || q.AnswerKey.Choice != "B" {
		t.Fatalf("audio=%q kunci=%q", q.Payload.AudioID, q.AnswerKey.Choice)
	}
}

func TestParseMultipleBlocks(t *testing.T) {
	res := Parse(`S: 1 PG
Soal satu.
A:) Satu
B:) Dua
JAWAB: A

S: 2 PG
Soal dua.
A:) Satu
B:) Dua
JAWAB: B`)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions) != 2 {
		t.Fatalf("soal = %d", len(res.Questions))
	}
}

func TestParseFlags(t *testing.T) {
	q := parseOne(t, `S: 1 PGX
Pilih semua yang benar.
MUTLAK: 1
PEKA: 1
URUT: 5
A:) Satu
B:) Dua
JAWAB: A,B`)
	if !q.AbsoluteEval || !q.CaseSensitive {
		t.Fatalf("flag mutlak=%v peka=%v", q.AbsoluteEval, q.CaseSensitive)
	}
}

func TestParseUnknownType(t *testing.T) {
	res := Parse(`S: 1 XYZ
Soal.
JAWAB: A`)
	if len(res.Errors) != 1 {
		t.Fatalf("error = %d, ingin 1", len(res.Errors))
	}
	if !strings.Contains(res.Errors[0].Message, "tidak dikenal") {
		t.Fatalf("pesan = %q", res.Errors[0].Message)
	}
}

func TestParseMissingAnswer(t *testing.T) {
	res := Parse(`S: 1 PG
Soal tanpa kunci.
A:) Satu
B:) Dua`)
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error kunci kosong")
	}
}

func TestParseInvalidRow(t *testing.T) {
	res := Parse(`S: 1 MTX
Isi tabel.
KOLOM: A
BARIS: tanpa sel
JAWAB:
x`)
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error baris matrix")
	}
}

func TestParseInvalidLabel(t *testing.T) {
	res := Parse(`S: 1 LBL
Beri label.
IMG: ` + mediaID + `
LABEL: kornea | abc | 30
JAWAB:
kornea`)
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error koordinat")
	}
}

func TestParseComments(t *testing.T) {
	q := parseOne(t, `# komentar di luar blok
S: 1 PG
# komentar di dalam blok
Soal dengan komentar.
A:) Satu
B:) Dua
JAWAB: A`)
	if strings.Contains(q.Payload.Text, "#") {
		t.Fatalf("komentar ikut terbaca: %q", q.Payload.Text)
	}
	if q.Payload.Text != "Soal dengan komentar." {
		t.Fatalf("teks = %q", q.Payload.Text)
	}
}

func TestTypeCodes(t *testing.T) {
	codes := TypeCodes()
	if len(codes) != 15 {
		t.Fatalf("kode = %d, ingin 15", len(codes))
	}
	if codes[0] != "PG" || codes[14] != "LBL" {
		t.Fatalf("urutan kode = %v", codes)
	}
}

func TestTypeFromCode(t *testing.T) {
	if ty, ok := TypeFromCode("pgx"); !ok || ty != question.TypeMultipleChoice {
		t.Fatalf("pgx = %v %v", ty, ok)
	}
	if _, ok := TypeFromCode("zzz"); ok {
		t.Fatal("zzz seharusnya tidak dikenal")
	}
}
