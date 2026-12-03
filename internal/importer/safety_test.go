package importer

import (
	"fmt"
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

// Format teks Word: isi adalah teks polos, jadi markup di-escape. Kunci
// pasangan di-escape dengan cara yang sama sehingga tetap cocok.
func TestTextImportEscapesHTML(t *testing.T) {
	data := buildDocx(t, []string{
		"S: 1 JD",
		"Jodohkan <b>ini</b>",
		"KIRI: <script>alert(1)</script>",
		"KANAN: satu",
		"KIRI: dua",
		"KANAN: tiga",
		"JAWAB:",
		"<script>alert(1)</script> = satu",
		"dua = tiga",
	})
	s := ParseWord(data)
	if len(s.Questions) != 1 || len(s.Questions[0].Errors) > 0 {
		t.Fatalf("hasil = %+v", s)
	}
	q := s.Questions[0].Question
	if strings.Contains(q.Payload.Text, "<b>") || strings.Contains(q.Payload.Pairs[0].Left, "<script") {
		t.Fatalf("markup tidak di-escape: %q / %q", q.Payload.Text, q.Payload.Pairs[0].Left)
	}
	if q.AnswerKey.Pairs[0].Left != q.Payload.Pairs[0].Left {
		t.Errorf("kunci %q tidak sama dengan isi %q", q.AnswerKey.Pairs[0].Left, q.Payload.Pairs[0].Left)
	}
}

// Penanda Media di alt text gambar hanya diterima bila ID-nya UUID.
func TestMediaRefRequiresUUID(t *testing.T) {
	data := []byte("gambar")
	sum := imageSum(data)
	evil := `"><img src=x onerror=alert(1)>xxxxxx`
	if _, ok := mediaRefFromDesc(mediaDescPrefix+evil+":"+sum, data); ok {
		t.Fatal("ID bukan UUID diterima")
	}
	id := "9850ed36-7414-4895-bb06-e4ada6c29c3e"
	if got, ok := mediaRefFromDesc(mediaDescPrefix+id+":"+sum, data); !ok || got != id {
		t.Fatalf("ID valid ditolak: %q %v", got, ok)
	}
	if h := question.ImageHTML(evil); h != "" {
		t.Errorf("ImageHTML menerima ID bukan UUID: %q", h)
	}
}

// Blok yang bermasalah tidak menggeser nomor soal sesudahnya.
func TestTextImportKeepsNumbers(t *testing.T) {
	data := buildDocx(t, []string{
		"S: 1 PG", "Satu", "A:) a", "B:) b", "JAWAB: A",
		"S: 2 PG", "Dua tanpa kunci", "A:) a", "B:) b",
		"S: 5 PG", "Lima", "A:) a", "B:) b", "JAWAB: B",
	})
	s := ParseWord(data)
	if len(s.Questions) != 3 {
		t.Fatalf("soal = %d, ingin 3", len(s.Questions))
	}
	want := []int{1, 2, 5}
	for i, q := range s.Questions {
		if q.Number != want[i] {
			t.Errorf("soal ke-%d bernomor %d, ingin %d", i+1, q.Number, want[i])
		}
	}
	if len(s.Questions[1].Errors) == 0 {
		t.Error("blok tanpa kunci tidak ditandai bermasalah")
	}
	if len(s.Questions[0].Errors) > 0 || len(s.Questions[2].Errors) > 0 {
		t.Errorf("blok valid ikut bermasalah: %+v", s.Questions)
	}
}

func drawing(rid string) string {
	return `<w:r><w:drawing><wp:inline><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="` + rid +
		`"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
}

func hasProblem(s Staged, part string) bool {
	for _, q := range s.Questions {
		for _, e := range q.Errors {
			if strings.Contains(e.Message, part) {
				return true
			}
		}
	}
	return false
}

// Jumlah gambar dan total ukuran setelah dekompresi dibatasi.
func TestDocxImageLimits(t *testing.T) {
	t.Run("jumlah", func(t *testing.T) {
		media := map[string][]byte{}
		var runs strings.Builder
		for i := 1; i <= maxDocxImages+1; i++ {
			media[fmt.Sprintf("g%03d.png", i)] = []byte(fmt.Sprintf("png%d", i))
			runs.WriteString(drawing(fmt.Sprintf("rIdImg%d", i)))
		}
		s := ParseWord(testDocx(t, tbl(row("Tipe", p("ESY")), row("1.", `<w:p>`+runs.String()+`</w:p>`)), media))
		if len(s.Images) != maxDocxImages {
			t.Errorf("gambar dibaca %d, ingin %d", len(s.Images), maxDocxImages)
		}
		if !hasProblem(s, "terlalu banyak") {
			t.Errorf("tidak ada galat jumlah gambar: %+v", s.Questions)
		}
	})
	t.Run("total ukuran", func(t *testing.T) {
		media := map[string][]byte{}
		var runs strings.Builder
		for i := 1; i <= 7; i++ {
			b := make([]byte, 9<<20)
			b[0] = byte(i)
			media[fmt.Sprintf("g%d.png", i)] = b
			runs.WriteString(drawing(fmt.Sprintf("rIdImg%d", i)))
		}
		s := ParseWord(testDocx(t, tbl(row("Tipe", p("ESY")), row("1.", `<w:p>`+runs.String()+`</w:p>`)), media))
		var total int
		for _, im := range s.Images {
			total += len(im.Data)
		}
		if total > maxDocxTotal {
			t.Errorf("total gambar %d melewati anggaran %d", total, maxDocxTotal)
		}
		if !hasProblem(s, "terlalu besar") {
			t.Errorf("tidak ada galat ukuran: %d gambar", len(s.Images))
		}
	})
}
