package importer

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"nalar/internal/domain/question"
)

// QIssue adalah satu galat atau pengingat beserta letaknya di berkas.
type QIssue struct {
	Where   string `json:"where"`
	Message string `json:"message"`
}

// StagedQuestion adalah satu soal hasil baca berkas yang belum disimpan.
type StagedQuestion struct {
	Number   int               `json:"number"` // nomor soal (slot) di bank
	Where    string            `json:"where"`  // mis. "Tabel ke-3"
	Code     string            `json:"code"`   // kode tipe di berkas
	Question question.Question `json:"question"`
	Errors   []QIssue          `json:"errors,omitempty"`
	Warnings []QIssue          `json:"warnings,omitempty"`
	// Empty: tabel templat yang sama sekali belum diisi; dilewati, bukan galat.
	Empty bool `json:"empty,omitempty"`
}

// OK melaporkan apakah soal bisa disimpan.
func (s StagedQuestion) OK() bool { return len(s.Errors) == 0 }

// Staged adalah hasil baca satu berkas impor.
type Staged struct {
	Questions []StagedQuestion `json:"questions"`
	Images    []WordImage      `json:"images,omitempty"`
	Errors    []QIssue         `json:"errors,omitempty"` // galat tingkat berkas
}

// ParseWord membaca berkas .docx berformat templat Word Nalar (satu tabel
// per soal). Berkas tanpa tabel soal dibaca dengan format penanda teks
// (S:, A:), JAWAB:) seperti tempel teks.
func ParseWord(data []byte) Staged {
	pkg, err := openDocx(data)
	if err != nil {
		return Staged{Errors: []QIssue{{Where: "Berkas", Message: err.Error()}}}
	}
	var out Staged
	tableNo := 0
	var walk func(n *xnode)
	walk = func(n *xnode) {
		for i := range n.Nodes {
			c := &n.Nodes[i]
			switch {
			case c.is("tbl"):
				tableNo++
				if sq, ok := pkg.readQuestionTable(c, tableNo); ok {
					out.Questions = append(out.Questions, sq)
				}
			case c.is("sdt"):
				if sc := c.child("sdtContent"); sc != nil {
					walk(sc)
				}
			}
		}
	}
	walk(pkg.body)
	out.Images = pkg.images
	if len(out.Questions) == 0 {
		text, err := docxText(data)
		if err == nil && strings.Contains(strings.ToUpper(text), "S:") {
			return stagedFromText(text)
		}
		out.Errors = append(out.Errors, QIssue{Where: "Berkas", Message: "tidak ada tabel soal. Gunakan templat Word dari tombol Templat Word di modal Import: setiap soal adalah satu tabel dengan baris Tipe di paling atas"})
	}
	markDuplicateNumbers(&out)
	return out
}

// FromResult mengubah hasil tempel teks/Excel menjadi daftar soal bernomor
// urut. Galat per baris menjadi galat berkas.
func FromResult(res Result) Staged {
	var out Staged
	for i, q := range res.Questions {
		out.Questions = append(out.Questions, StagedQuestion{Number: i + 1, Where: fmt.Sprintf("Soal ke-%d", i+1), Code: typeCode(q.Type), Question: q})
	}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, QIssue{Where: fmt.Sprintf("Baris %d", e.Line), Message: e.Message})
	}
	return out
}

// stagedFromText membaca format penanda teks (S:, A:), JAWAB:) menjadi soal
// bernomor. Nomor diambil dari "S: <nomor>"; blok tanpa nomor memakai
// urutannya. Blok yang bermasalah tetap ikut sebagai soal ber-galat supaya
// nomor soal sesudahnya tidak bergeser dan soal lama di nomor itu tidak
// tertimpa.
func stagedFromText(text string) Staged {
	var out Staged
	for i, b := range splitBlocks(text) {
		n := i + 1
		var numErr string
		if b.number != "" {
			v, err := strconv.Atoi(strings.TrimRight(b.number, ".)"))
			switch {
			case err == nil && v > 0:
				n = v
			case err != nil && b.typeCode == "":
				// "S: JD" tanpa nomor: kata pertama adalah kode tipe.
				if _, ok := TypeFromCode(b.number); ok {
					b.typeCode = b.number
					break
				}
				numErr = fmt.Sprintf("nomor soal %q bukan angka. Tulis S: <nomor> <tipe>, mis. S: 3 PG", b.number)
			default:
				numErr = fmt.Sprintf("nomor soal %q bukan angka. Tulis S: <nomor> <tipe>, mis. S: 3 PG", b.number)
			}
		}
		sq := StagedQuestion{Number: n, Where: fmt.Sprintf("Soal ke-%d (baris %d)", i+1, b.startLine), Code: strings.ToUpper(b.typeCode)}
		if numErr != "" {
			sq.Number = 0
			sq.Errors = append(sq.Errors, QIssue{Where: fmt.Sprintf("baris %d", b.startLine), Message: numErr})
		}
		q, errs := parseBlock(b)
		for _, e := range errs {
			sq.Errors = append(sq.Errors, QIssue{Where: fmt.Sprintf("baris %d", e.Line), Message: e.Message})
		}
		if len(errs) == 0 {
			sq.Question = q
			sq.Code = typeCode(q.Type)
		}
		out.Questions = append(out.Questions, sq)
	}
	markDuplicateNumbers(&out)
	return out
}

func typeCode(t question.Type) string {
	for code, ty := range typeCodes {
		if ty == t && code != "PGC" {
			return code
		}
	}
	return ""
}

func markDuplicateNumbers(s *Staged) {
	first := map[int]string{}
	for i := range s.Questions {
		q := &s.Questions[i]
		if q.Number <= 0 {
			continue
		}
		if w, ok := first[q.Number]; ok {
			q.Errors = append(q.Errors, QIssue{Where: "baris nomor", Message: fmt.Sprintf("nomor %d sudah dipakai di %s. Setiap nomor hanya boleh satu kali", q.Number, strings.ToLower(w))})
			continue
		}
		first[q.Number] = q.Where
	}
}

// wordRow adalah satu baris tabel soal: penanda (kolom kiri) dan isi (kanan).
type wordRow struct {
	no    int // urutan baris di tabel, mulai 1
	label string
	cell  cellContent
}

type tableBuilder struct {
	sq      *StagedQuestion
	header  map[string]*wordRow // tipe, kunci, kolom, kelompok
	stem    *wordRow            // baris nomor + teks soal
	rows    []wordRow           // baris setelah baris soal
	keyText string
}

var numberLabel = regexp.MustCompile(`^(\d+)\s*[.)]?$`)

// readQuestionTable membaca satu tabel. ok=false bila tabel bukan tabel soal
// (tidak punya baris Tipe/TS dan tidak punya baris nomor).
func (p *docxPackage) readQuestionTable(tbl *xnode, tableNo int) (StagedQuestion, bool) {
	sq := StagedQuestion{Where: fmt.Sprintf("Tabel ke-%d", tableNo)}
	b := &tableBuilder{sq: &sq, header: map[string]*wordRow{}}
	rowNo := 0
	for i := range tbl.Nodes {
		tr := &tbl.Nodes[i]
		if !tr.is("tr") {
			continue
		}
		rowNo++
		var cells []*xnode
		for j := range tr.Nodes {
			if tr.Nodes[j].is("tc") {
				cells = append(cells, &tr.Nodes[j])
			}
		}
		if len(cells) == 0 {
			continue
		}
		var left, right cellContent
		if len(cells) == 1 {
			right = p.readCell(cells[0])
		} else {
			left = p.readCell(cells[0])
			right = p.readCell(cells[len(cells)-1])
			if len(cells) > 2 {
				b.warn(fmt.Sprintf("baris %d", rowNo), "baris ini punya lebih dari dua kolom; hanya kolom pertama dan terakhir yang dibaca")
			}
		}
		for _, w := range left.Warnings {
			b.warn(fmt.Sprintf("baris %d", rowNo), w)
		}
		for _, pr := range left.Problems {
			b.fail(fmt.Sprintf("baris %d", rowNo), pr)
		}
		row := wordRow{no: rowNo, label: strings.TrimSpace(left.Text), cell: right}
		if b.stem == nil {
			switch normLabel(row.label) {
			case "tipe", "ts":
				b.header["tipe"] = &row
				continue
			case "kunci", "kj":
				b.header["kunci"] = &row
				continue
			case "abs", "kd":
				continue
			}
			if m := numberLabel.FindStringSubmatch(row.label); m != nil {
				n, _ := strconv.Atoi(m[1])
				sq.Number = n
				b.stem = &row
				continue
			}
		}
		if b.stem != nil {
			switch normLabel(row.label) {
			case "kolom":
				b.header["kolom"] = &row
				continue
			case "audio", "catatan":
				// Catatan dari templat unduhan (audio Listening, posisi label).
				continue
			case "kelompok":
				b.header["kelompok"] = &row
				continue
			case "kunci", "kj":
				b.header["kunci"] = &row
				continue
			}
		}
		if b.stem == nil {
			// Baris sebelum baris nomor yang bukan Tipe/Kunci: abaikan bila
			// kosong, laporkan bila berisi.
			if row.label != "" || strings.TrimSpace(row.cell.Text) != "" {
				b.warn(fmt.Sprintf("baris %d", rowNo), fmt.Sprintf("baris %q tidak dikenali dan dilewati", row.label))
			}
			continue
		}
		b.rows = append(b.rows, row)
	}
	if b.header["tipe"] == nil && b.stem == nil {
		return sq, false
	}
	b.build()
	return sq, true
}

func normLabel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.TrimSuffix(s, ":")
}

func (b *tableBuilder) fail(where, msg string) {
	b.sq.Errors = append(b.sq.Errors, QIssue{Where: where, Message: msg})
}

func (b *tableBuilder) warn(where, msg string) {
	b.sq.Warnings = append(b.sq.Warnings, QIssue{Where: where, Message: msg})
}

func (b *tableBuilder) rowWhere(r wordRow) string {
	if r.label != "" {
		return fmt.Sprintf("baris %d (%s)", r.no, r.label)
	}
	return fmt.Sprintf("baris %d", r.no)
}

// cellIssues memindahkan masalah dan pengingat sel ke soal.
func (b *tableBuilder) cellIssues(where string, c cellContent) {
	for _, p := range c.Problems {
		b.fail(where, p)
	}
	for _, w := range c.Warnings {
		b.warn(where, w)
	}
}

func (b *tableBuilder) build() {
	tipe := b.header["tipe"]
	if tipe == nil {
		b.fail("tabel", "tabel ini tidak punya baris Tipe. Tambahkan baris paling atas: Tipe | kode tipe soal (PG, PGX, ESY, ...)")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(tipe.cell.Text))
	b.sq.Code = code
	t, ok := TypeFromCode(code)
	if !ok {
		b.fail(b.rowWhere(*tipe), fmt.Sprintf("kode tipe %q tidak dikenal. Pakai salah satu: %s", tipe.cell.Text, strings.Join(TypeCodes(), ", ")))
		return
	}
	if b.stem == nil {
		b.fail("tabel", "tabel ini tidak punya baris nomor soal. Tambahkan baris: nomor (mis. 7.) | teks soal")
		return
	}
	if b.sq.Number <= 0 {
		b.fail(b.rowWhere(*b.stem), "nomor soal harus angka 1 atau lebih")
	}
	if b.blank() {
		b.sq.Empty = true
		return
	}
	q := &b.sq.Question
	q.Type = t
	stemWhere := b.rowWhere(*b.stem)
	b.cellIssues(stemWhere, b.stem.cell)
	if k := b.header["kunci"]; k != nil {
		b.cellIssues(b.rowWhere(*k), k.cell)
		b.keyText = strings.TrimSpace(k.cell.Text)
	}
	for _, r := range b.rows {
		b.cellIssues(b.rowWhere(r), r.cell)
	}
	if t != question.TypeCloze {
		q.Payload.Text = b.stem.cell.HTML
		if strings.TrimSpace(stripTags(q.Payload.Text)) == "" && !hasImage(b.stem.cell) {
			b.fail(stemWhere, "teks soal masih kosong")
		}
	}
	switch t {
	case question.TypeSingleChoice, question.TypeListening, question.TypeMultipleChoice:
		b.choice(t)
	case question.TypeEssay:
		if k := b.header["kunci"]; k != nil {
			q.AnswerKey.Reference = k.cell.HTML
		}
	case question.TypeShortAnswer:
		b.shortAnswer()
	case question.TypeMatching, question.TypeMatchingMany:
		b.matching(t)
	case question.TypeOrdering:
		b.ordering()
	case question.TypeTrueFalseMulti:
		b.trueFalse()
	case question.TypeAgreeDisagree:
		b.agree()
	case question.TypeMatrixCheck:
		b.matrixCheck()
	case question.TypeMatrixText:
		b.matrixText()
	case question.TypeCategorize:
		b.categorize()
	case question.TypeCloze:
		b.cloze()
	case question.TypeImageLabel:
		b.imageLabel()
	}
	if len(b.sq.Errors) == 0 {
		if err := q.Validate(); err != nil && !b.tolerated(t, err) {
			b.fail("soal", strings.TrimPrefix(err.Error(), question.ErrInvalid.Error()+": "))
		}
	}
}

// blank: sel soal, kunci, dan semua baris opsi kosong (nomor belum dikerjakan).
func (b *tableBuilder) blank() bool {
	if strings.TrimSpace(b.stem.cell.Text) != "" || hasImage(b.stem.cell) || b.keyText != "" {
		return false
	}
	if k := b.header["kunci"]; k != nil && strings.TrimSpace(k.cell.Text) != "" {
		return false
	}
	for _, name := range []string{"kolom", "kelompok"} {
		if h := b.header[name]; h != nil && strings.TrimSpace(h.cell.Text) != "" {
			return false
		}
	}
	return len(b.filled()) == 0
}

// tolerated: kekurangan yang diisi lewat editor setelah impor (audio
// Listening, posisi label gambar) tidak menghalangi simpan.
func (b *tableBuilder) tolerated(t question.Type, err error) bool {
	msg := err.Error()
	return t == question.TypeListening && strings.Contains(msg, "audio")
}

// filled mengembalikan baris yang punya isi (baris kosong dari templat dilewati).
func (b *tableBuilder) filled() []wordRow {
	out := make([]wordRow, 0, len(b.rows))
	for _, r := range b.rows {
		if strings.TrimSpace(r.cell.Text) == "" && !hasImage(r.cell) && strings.TrimSpace(stripTags(r.cell.HTML)) == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (b *tableBuilder) keyRowWhere() string {
	if k := b.header["kunci"]; k != nil {
		return b.rowWhere(*k)
	}
	return "baris Kunci"
}

func (b *tableBuilder) choice(t question.Type) {
	q := &b.sq.Question
	keys := map[string]bool{}
	var letters []string
	for _, r := range b.filled() {
		key := strings.ToUpper(strings.TrimSpace(r.label))
		if key == "" {
			b.fail(b.rowWhere(r), "opsi belum punya huruf di kolom kiri (A, B, C, ...)")
			continue
		}
		if keys[key] {
			b.fail(b.rowWhere(r), fmt.Sprintf("huruf opsi %s dipakai dua kali", key))
			continue
		}
		keys[key] = true
		letters = append(letters, key)
		q.Payload.Options = append(q.Payload.Options, question.Option{Key: key, Text: r.cell.HTML})
	}
	if len(q.Payload.Options) < 2 {
		b.fail("opsi", "isi minimal dua opsi jawaban")
	}
	if b.keyText == "" {
		b.fail(b.keyRowWhere(), "kunci jawaban masih kosong")
		return
	}
	parts := splitList(strings.ToUpper(b.keyText))
	for _, p := range parts {
		if !keys[p] {
			b.fail(b.keyRowWhere(), fmt.Sprintf("huruf %s tidak ada di opsi. Pilih dari %s", p, strings.Join(letters, ", ")))
			return
		}
	}
	if t == question.TypeMultipleChoice {
		q.AnswerKey.Choices = parts
		return
	}
	if len(parts) != 1 {
		b.fail(b.keyRowWhere(), "pilihan ganda hanya boleh satu kunci. Untuk lebih dari satu kunci, pakai tipe PGX")
		return
	}
	q.AnswerKey.Choice = parts[0]
	if t == question.TypeListening {
		b.warn("soal", "audio belum ada. Unggah audionya di editor soal setelah impor")
	}
}

func (b *tableBuilder) shortAnswer() {
	q := &b.sq.Question
	for _, s := range strings.FieldsFunc(b.keyText, func(r rune) bool { return r == ';' || r == '\n' }) {
		if s = strings.TrimSpace(s); s != "" {
			q.AnswerKey.Texts = append(q.AnswerKey.Texts, s)
		}
	}
	if len(q.AnswerKey.Texts) == 0 {
		b.fail(b.keyRowWhere(), "kunci jawaban masih kosong. Pisahkan beberapa jawaban yang diterima dengan titik koma (;)")
	}
}

// matching: kiri 1,2,3 dan kanan a,b,c; kunci "1-a, 2-c". Format lama
// A1-A2 dan baris kiri kosong (pengecoh JDX) juga diterima.
func (b *tableBuilder) matching(t question.Type) {
	q := &b.sq.Question
	items := map[string]wordRow{}
	var order []string
	var blanks []wordRow
	for _, r := range b.filled() {
		id := strings.ToLower(strings.TrimSpace(r.label))
		if id == "" {
			blanks = append(blanks, r)
			continue
		}
		if _, dup := items[id]; dup {
			b.fail(b.rowWhere(r), fmt.Sprintf("penanda %s dipakai dua kali", r.label))
			continue
		}
		items[id] = r
		order = append(order, id)
	}
	if b.keyText == "" {
		b.fail(b.keyRowWhere(), "kunci pasangan masih kosong. Tulis seperti 1-a, 2-c, 3-b")
		return
	}
	used := map[string]bool{}
	for _, pair := range strings.FieldsFunc(b.keyText, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		l, r, ok := strings.Cut(pair, "-")
		if !ok {
			l, r, ok = strings.Cut(pair, "=")
		}
		l, r = strings.ToLower(strings.TrimSpace(l)), strings.ToLower(strings.TrimSpace(r))
		if !ok || l == "" || r == "" {
			b.fail(b.keyRowWhere(), fmt.Sprintf("pasangan %q tidak bisa dibaca. Tulis seperti 1-a", pair))
			continue
		}
		lr, okL := items[l]
		rr, okR := items[r]
		if !okL || !okR {
			missing := l
			if okL {
				missing = r
			}
			b.fail(b.keyRowWhere(), fmt.Sprintf("penanda %s di kunci tidak ada di tabel", missing))
			continue
		}
		used[l], used[r] = true, true
		p := question.Pair{Left: lr.cell.HTML, Right: rr.cell.HTML}
		q.Payload.Pairs = append(q.Payload.Pairs, p)
		q.AnswerKey.Pairs = append(q.AnswerKey.Pairs, p)
	}
	for _, id := range order {
		if used[id] {
			continue
		}
		r := items[id]
		if isLeftID(id) {
			b.fail(b.rowWhere(r), fmt.Sprintf("item kiri %s belum punya pasangan di Kunci", r.label))
			continue
		}
		q.Payload.Distractors = append(q.Payload.Distractors, r.cell.HTML)
	}
	for _, r := range blanks {
		q.Payload.Distractors = append(q.Payload.Distractors, r.cell.HTML)
	}
	if t == question.TypeMatching && len(q.Payload.Distractors) > 0 {
		b.warn("soal", fmt.Sprintf("ada %d pilihan kanan tanpa pasangan. Menjodohkan 1-1 tidak memakai pengecoh; pakai tipe JDX bila memang ada pengecoh", len(q.Payload.Distractors)))
		q.Payload.Distractors = nil
	}
}

// isLeftID: penanda sisi kiri berupa angka (1, 2) atau format lama
// berakhiran 1 (A1, B1).
func isLeftID(id string) bool {
	if _, err := strconv.Atoi(id); err == nil {
		return true
	}
	return len(id) >= 2 && strings.HasSuffix(id, "1") && unicode.IsLetter(rune(id[0]))
}

func (b *tableBuilder) ordering() {
	q := &b.sq.Question
	for _, r := range b.filled() {
		q.Payload.Items = append(q.Payload.Items, r.cell.HTML)
		q.AnswerKey.Order = append(q.AnswerKey.Order, r.cell.HTML)
	}
	if len(q.Payload.Items) < 2 {
		b.fail("item", "isi minimal dua item yang diurutkan, urut dari atas")
	}
}

func (b *tableBuilder) trueFalse() {
	q := &b.sq.Question
	for _, r := range b.filled() {
		var v bool
		switch strings.ToUpper(strings.TrimSpace(r.label)) {
		case "B", "BENAR", "Y", "YA", "T", "TRUE":
			v = true
		case "S", "SALAH", "N", "TIDAK", "F", "FALSE":
			v = false
		default:
			b.fail(b.rowWhere(r), "kolom kiri harus B (benar) atau S (salah)")
			continue
		}
		q.Payload.Statements = append(q.Payload.Statements, question.Statement{Text: r.cell.HTML})
		q.AnswerKey.Booleans = append(q.AnswerKey.Booleans, v)
	}
	if len(q.Payload.Statements) == 0 {
		b.fail("pernyataan", "isi minimal satu pernyataan dengan B atau S di kolom kiri")
	}
}

func (b *tableBuilder) agree() {
	q := &b.sq.Question
	for _, r := range b.filled() {
		q.Payload.Statements = append(q.Payload.Statements, question.Statement{Text: r.cell.HTML})
	}
	if k := b.header["kunci"]; k != nil {
		q.AnswerKey.Reference = k.cell.HTML
	}
	if len(q.Payload.Statements) == 0 {
		b.fail("argumen", "isi minimal satu argumen")
	}
}

// headerList membaca baris Kolom/Kelompok: nama dipisah titik koma.
func (b *tableBuilder) headerList(name string) []string {
	r := b.header[name]
	if r == nil {
		return nil
	}
	var out []string
	for _, s := range strings.Split(r.cell.Text, ";") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// letterIndexes mengubah "a,c" menjadi indeks 0 dan 2.
func letterIndexes(s string, n int) ([]int, error) {
	var out []int
	for _, p := range splitList(strings.ToLower(s)) {
		if len(p) != 1 || p[0] < 'a' || int(p[0]-'a') >= n {
			return nil, fmt.Errorf("%q bukan huruf kolom yang ada", p)
		}
		out = append(out, int(p[0]-'a'))
	}
	return out, nil
}

func (b *tableBuilder) matrixCheck() {
	q := &b.sq.Question
	cols := b.headerList("kolom")
	if len(cols) == 0 {
		b.fail("tabel", "baris Kolom belum ada. Tambahkan baris Kolom | Setuju; Ragu; Tidak (nama kolom dipisah titik koma) di bawah baris soal")
		return
	}
	q.Payload.Columns = cols
	for _, r := range b.filled() {
		idx, err := letterIndexes(r.label, len(cols))
		if err != nil || len(idx) == 0 {
			b.fail(b.rowWhere(r), fmt.Sprintf("kolom kiri berisi huruf kolom yang benar, mis. a atau a,c (kolom a sampai %c)", rune('a'+len(cols)-1))) //nolint:gosec // jumlah kolom kecil (huruf a-z)
			continue
		}
		q.Payload.Rows = append(q.Payload.Rows, question.MatrixRow{Label: r.cell.HTML, Cells: make([]string, len(cols))})
		checks := make([]bool, len(cols))
		for _, i := range idx {
			checks[i] = true
		}
		q.AnswerKey.Checks = append(q.AnswerKey.Checks, checks...)
	}
}

func (b *tableBuilder) matrixText() {
	q := &b.sq.Question
	cols := b.headerList("kolom")
	if len(cols) == 0 {
		b.fail("tabel", "baris Kolom belum ada. Tambahkan baris Kolom | Nama; Ibu kota (nama kolom dipisah titik koma) di bawah baris soal")
		return
	}
	q.Payload.Columns = cols
	for _, r := range b.filled() {
		var cells []string
		for _, s := range strings.Split(r.cell.Text, ";") {
			cells = append(cells, strings.TrimSpace(s))
		}
		if len(cells) != len(cols) {
			b.fail(b.rowWhere(r), fmt.Sprintf("isi %d jawaban dipisah titik koma, satu untuk setiap kolom (%s)", len(cols), strings.Join(cols, "; ")))
			continue
		}
		label := strings.TrimSpace(r.label)
		if label == "" {
			b.fail(b.rowWhere(r), "kolom kiri berisi nama baris")
			continue
		}
		q.Payload.Rows = append(q.Payload.Rows, question.MatrixRow{Label: label, Cells: make([]string, len(cols))})
		q.AnswerKey.Cells = append(q.AnswerKey.Cells, cells...)
	}
}

func (b *tableBuilder) categorize() {
	q := &b.sq.Question
	names := b.headerList("kelompok")
	if len(names) < 2 {
		b.fail("tabel", "baris Kelompok belum ada atau kurang dari dua. Tambahkan baris Kelompok | Mamalia; Reptil di bawah baris soal")
		return
	}
	items := make([][]string, len(names))
	for _, r := range b.filled() {
		idx, err := letterIndexes(r.label, len(names))
		if err != nil || len(idx) != 1 {
			b.fail(b.rowWhere(r), fmt.Sprintf("kolom kiri berisi satu huruf kelompok (a sampai %c)", rune('a'+len(names)-1))) //nolint:gosec // jumlah kelompok kecil (huruf a-z)
			continue
		}
		items[idx[0]] = append(items[idx[0]], r.cell.HTML)
	}
	for i, n := range names {
		q.Payload.Categories = append(q.Payload.Categories, question.Category{Name: n, Items: items[i]})
		for range items[i] {
			q.AnswerKey.Groups = append(q.AnswerKey.Groups, n)
		}
	}
}

var clozeMarker = regexp.MustCompile(`\[\[(.+?)\]\]`)

func (b *tableBuilder) cloze() {
	q := &b.sq.Question
	text := b.stem.cell.Text
	n := 0
	q.Payload.ClozeText = clozeMarker.ReplaceAllStringFunc(text, func(m string) string {
		n++
		ans := strings.TrimSpace(clozeMarker.FindStringSubmatch(m)[1])
		q.Payload.Blanks = append(q.Payload.Blanks, question.Blank{Index: n, Text: ans})
		q.AnswerKey.Blanks = append(q.AnswerKey.Blanks, ans)
		return fmt.Sprintf("{{%d}}", n)
	})
	if n == 0 {
		b.fail(b.rowWhere(*b.stem), "belum ada titik kosong. Tulis jawabannya di dalam [[ ]], mis. Ibu kota Indonesia adalah [[Jakarta]].")
	}
	if hasImage(b.stem.cell) {
		b.warn(b.rowWhere(*b.stem), "gambar di soal rumpang tidak ikut; soal rumpang hanya berisi teks")
	}
}

func (b *tableBuilder) imageLabel() {
	q := &b.sq.Question
	switch {
	case len(b.stem.cell.Images) > 0:
		q.Payload.ImageID = WordImageRef(b.stem.cell.Images[0])
		q.Payload.Text = removeWordImage(q.Payload.Text, b.stem.cell.Images[0])
	case len(b.stem.cell.MediaRefs) > 0:
		id := b.stem.cell.MediaRefs[0]
		q.Payload.ImageID = id
		q.Payload.Text = strings.Replace(q.Payload.Text, question.ImageHTML(id), "", 1)
	default:
		b.fail(b.rowWhere(*b.stem), "soal label gambar butuh satu gambar di sel soal")
		return
	}
	for _, r := range b.filled() {
		label := strings.TrimSpace(r.cell.Text)
		// Key adalah teks yang dipilih peserta, jadi harus sama dengan kuncinya.
		q.Payload.Labels = append(q.Payload.Labels, question.LabelPoint{Key: label})
		q.AnswerKey.Labels = append(q.AnswerKey.Labels, label)
	}
	if len(q.Payload.Labels) == 0 {
		b.fail("label", "isi minimal satu label, satu per baris")
		return
	}
	b.warn("soal", "posisi titik label belum diatur. Atur di editor soal setelah impor")
}

func hasImage(c cellContent) bool { return len(c.Images) > 0 || len(c.MediaRefs) > 0 }

// WordImageRef adalah penanda sementara gambar Word di field ID media
// (mis. ImageID label gambar), diganti ID Media saat disimpan.
func WordImageRef(i int) string { return fmt.Sprintf("word-img:%d", i) }

func removeWordImage(h string, i int) string {
	re := regexp.MustCompile(fmt.Sprintf(`<img data-word-img="%d"[^>]*>`, i))
	return re.ReplaceAllString(h, "")
}

// splitList memecah daftar dipisah koma, titik koma, spasi, atau baris baru.
func splitList(s string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || unicode.IsSpace(r) })
	out := make([]string, 0, len(f))
	for _, p := range f {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string {
	return strings.ReplaceAll(tagRe.ReplaceAllString(s, ""), "&nbsp;", " ")
}

// SortByNumber mengurutkan soal menurut nomor.
func (s *Staged) SortByNumber() {
	sort.SliceStable(s.Questions, func(i, j int) bool { return s.Questions[i].Number < s.Questions[j].Number })
}

var wordImgRe = regexp.MustCompile(`<img data-word-img="(\d+)"([^>]*)>`)

// MapHTML menerapkan f ke setiap teks HTML di soal (teks, opsi, pasangan,
// item, pernyataan, label, kategori, rujukan, kunci urutan/pasangan).
func MapHTML(q *question.Question, f func(string) string) {
	p, k := &q.Payload, &q.AnswerKey
	p.Text = f(p.Text)
	for i := range p.Options {
		p.Options[i].Text = f(p.Options[i].Text)
	}
	for i := range p.Pairs {
		p.Pairs[i].Left, p.Pairs[i].Right = f(p.Pairs[i].Left), f(p.Pairs[i].Right)
	}
	for i := range k.Pairs {
		k.Pairs[i].Left, k.Pairs[i].Right = f(k.Pairs[i].Left), f(k.Pairs[i].Right)
	}
	for i := range p.Distractors {
		p.Distractors[i] = f(p.Distractors[i])
	}
	for i := range p.Items {
		p.Items[i] = f(p.Items[i])
	}
	for i := range k.Order {
		k.Order[i] = f(k.Order[i])
	}
	for i := range p.Statements {
		p.Statements[i].Text = f(p.Statements[i].Text)
	}
	for i := range p.Rows {
		p.Rows[i].Label = f(p.Rows[i].Label)
	}
	for i := range p.Categories {
		for j := range p.Categories[i].Items {
			p.Categories[i].Items[j] = f(p.Categories[i].Items[j])
		}
	}
	k.Reference = f(k.Reference)
}

// WordImagesIn mengembalikan indeks gambar Word yang dipakai soal.
func WordImagesIn(q question.Question) []int {
	seen := map[int]bool{}
	var out []int
	add := func(i int) {
		if !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	MapHTML(&q, func(s string) string {
		for _, m := range wordImgRe.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			add(n)
		}
		return s
	})
	if ref, ok := strings.CutPrefix(q.Payload.ImageID, "word-img:"); ok {
		if n, err := strconv.Atoi(ref); err == nil {
			add(n)
		}
	}
	return out
}

// ResolveWordImages mengganti penanda gambar Word dengan src yang diberikan
// url(i) (alamat Media setelah diunggah, atau alamat pratinjau sementara).
// mediaID(i) dipakai untuk atribut data-media-id dan ImageID; kosong untuk
// pratinjau.
func ResolveWordImages(q *question.Question, url func(int) string, mediaID func(int) string) {
	MapHTML(q, func(s string) string {
		return wordImgRe.ReplaceAllStringFunc(s, func(m string) string {
			sm := wordImgRe.FindStringSubmatch(m)
			n, _ := strconv.Atoi(sm[1])
			attrs := strings.TrimSpace(strings.Replace(sm[2], `alt=""`, "", 1))
			out := `<img src="` + url(n) + `" alt=""`
			if id := mediaID(n); id != "" {
				out += ` data-media-id="` + id + `"`
			}
			if attrs != "" {
				out += " " + attrs
			}
			return out + ">"
		})
	})
	if ref, ok := strings.CutPrefix(q.Payload.ImageID, "word-img:"); ok {
		if n, err := strconv.Atoi(ref); err == nil {
			q.Payload.ImageID = mediaID(n)
		}
	}
}
