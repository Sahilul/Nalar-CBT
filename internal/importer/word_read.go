package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"path"
	"strconv"
	"strings"

	"nalar/internal/domain/question"
)

// Batas ukuran supaya berkas Word rusak atau "zip bomb" tidak menghabiskan memori.
const (
	maxDocxPart  = 50 << 20 // document.xml
	maxDocxImage = 10 << 20 // satu gambar
	// maxDocxTotal adalah anggaran total isi berkas yang dibaca setelah
	// dekompresi (dokumen + semua gambar).
	maxDocxTotal  = 60 << 20
	maxDocxImages = 300 // jumlah gambar berbeda per berkas
)

// WordImage adalah gambar dari berkas Word yang belum diunggah ke Media.
// Di HTML soal ditandai <img data-word-img="N"> (N = indeks di daftar ini).
type WordImage struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

// docxPackage adalah isi berkas .docx yang dibutuhkan importer.
type docxPackage struct {
	files    map[string]*zip.File
	rels     map[string]string // rId -> target (relatif ke word/)
	ordered  map[string]bool   // numId -> daftar bernomor (bukan poin)
	body     *xnode
	images   []WordImage
	imageIdx map[string]int // target -> indeks images
	used     int64          // total byte yang sudah dibaca (anggaran maxDocxTotal)
	sums     map[string]string
}

func openDocx(data []byte) (*docxPackage, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("berkas bukan .docx yang valid. Simpan ulang dari Word sebagai Dokumen Word (.docx)")
	}
	p := &docxPackage{files: map[string]*zip.File{}, rels: map[string]string{}, ordered: map[string]bool{}, imageIdx: map[string]int{}}
	for _, f := range zr.File {
		p.files[path.Clean(f.Name)] = f
	}
	raw, err := p.read("word/document.xml", maxDocxPart)
	if err != nil {
		return nil, errors.New("berkas .docx tidak berisi dokumen Word")
	}
	var doc xnode
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("isi dokumen Word tidak dapat dibaca: %w", err)
	}
	p.body = doc.child("body")
	if p.body == nil {
		return nil, errors.New("dokumen Word kosong")
	}
	p.loadRels()
	p.loadNumbering()
	return p, nil
}

func (p *docxPackage) read(name string, limit int64) ([]byte, error) {
	f, ok := p.files[name]
	if !ok {
		return nil, fmt.Errorf("%s tidak ada", name)
	}
	if rest := maxDocxTotal - p.used; limit > rest {
		limit = rest
	}
	if limit < 0 || f.UncompressedSize64 > uint64(limit) { //nolint:gosec // limit sudah dipastikan tidak negatif
		return nil, fmt.Errorf("%s terlalu besar", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	// Baca satu byte lebih untuk mendeteksi ukuran yang dipalsukan di header zip.
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	p.used += int64(len(data))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s terlalu besar", name)
	}
	return data, nil
}

func (p *docxPackage) loadRels() {
	raw, err := p.read("word/_rels/document.xml.rels", maxDocxPart)
	if err != nil {
		return
	}
	var rels xnode
	if xml.Unmarshal(raw, &rels) != nil {
		return
	}
	for i := range rels.Nodes {
		r := &rels.Nodes[i]
		id, _ := r.attr("Id")
		target, _ := r.attr("Target")
		if mode, _ := r.attr("TargetMode"); mode == "External" {
			target = "external:" + target
		}
		p.rels[id] = target
	}
}

// loadNumbering menandai numId yang berupa daftar bernomor (1, a, i, ...).
func (p *docxPackage) loadNumbering() {
	raw, err := p.read("word/numbering.xml", maxDocxPart)
	if err != nil {
		return
	}
	var num xnode
	if xml.Unmarshal(raw, &num) != nil {
		return
	}
	abstract := map[string]bool{}
	for i := range num.Nodes {
		a := &num.Nodes[i]
		if a.XMLName.Local != "abstractNum" {
			continue
		}
		id, _ := a.attr("abstractNumId")
		if lvl := a.child("lvl"); lvl != nil {
			f, _ := lvl.val("numFmt")
			abstract[id] = f != "" && f != "bullet" && f != "none"
		}
	}
	for i := range num.Nodes {
		n := &num.Nodes[i]
		if n.XMLName.Local != "num" {
			continue
		}
		id, _ := n.attr("numId")
		aid, _ := n.val("abstractNumId")
		p.ordered[id] = abstract[aid]
	}
}

// relPath mengubah rId menjadi nama berkas di dalam paket.
func (p *docxPackage) relPath(rid string) string {
	target := p.rels[rid]
	if strings.HasPrefix(target, "/") {
		return path.Clean(strings.TrimPrefix(target, "/"))
	}
	return path.Clean(path.Join("word", target))
}

// image mendaftarkan gambar dari relasi rId dan mengembalikan indeksnya.
func (p *docxPackage) image(rid string) (int, error) {
	target, ok := p.rels[rid]
	if !ok {
		return 0, errors.New("gambar tidak ditemukan di berkas")
	}
	if strings.HasPrefix(target, "external:") {
		return 0, errors.New("gambar ditautkan dari luar berkas. Sisipkan gambar langsung (Sisipkan > Gambar > Perangkat ini)")
	}
	name := p.relPath(rid)
	if i, ok := p.imageIdx[name]; ok {
		return i, nil
	}
	if len(p.images) >= maxDocxImages {
		return 0, fmt.Errorf("gambar di berkas terlalu banyak (maksimal %d). Pecah soal ke beberapa berkas", maxDocxImages)
	}
	mime := imageMime(name)
	if mime == "" {
		return 0, fmt.Errorf("format gambar %s tidak didukung. Gunakan PNG atau JPG", strings.ToUpper(strings.TrimPrefix(path.Ext(name), ".")))
	}
	data, err := p.read(name, maxDocxImage)
	if err != nil {
		return 0, errors.New("gambar terlalu besar (maksimal 10 MB per gambar, 60 MB per berkas) atau rusak")
	}
	p.images = append(p.images, WordImage{Name: path.Base(name), Mime: mime, Data: data})
	p.imageIdx[name] = len(p.images) - 1
	return len(p.images) - 1, nil
}

// imageSum mengembalikan sidik isi gambar rId (lihat mediaRefFromSum),
// dihitung sekali per berkas gambar.
func (p *docxPackage) imageSum(rid string) (string, error) {
	name := p.relPath(rid)
	if sum, ok := p.sums[name]; ok {
		return sum, nil
	}
	var data []byte
	if i, ok := p.imageIdx[name]; ok {
		data = p.images[i].Data
	} else {
		d, err := p.read(name, maxDocxImage)
		if err != nil {
			return "", err
		}
		data = d
	}
	if p.sums == nil {
		p.sums = map[string]string{}
	}
	p.sums[name] = imageSum(data)
	return p.sums[name], nil
}

func imageMime(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	}
	return ""
}

// cellContent adalah isi satu sel tabel: HTML untuk soal/opsi, teks polos
// untuk penanda (Tipe, Kunci, A, 1, B/S), dan masalah yang ditemukan.
type cellContent struct {
	HTML      string
	Text      string
	Images    []int
	MediaRefs []string // gambar Media Nalar yang dipakai ulang (templat unduhan)
	Problems  []string
	Warnings  []string
}

// cellReader mengubah isi sel Word menjadi HTML editor Nalar.
type cellReader struct {
	pkg *docxPackage
	out *cellContent
}

func (p *docxPackage) readCell(tc *xnode) cellContent {
	var out cellContent
	r := &cellReader{pkg: p, out: &out}
	var blocks []htmlBlock
	var texts []string
	r.blocks(tc, &blocks, &texts)
	out.HTML = joinBlocks(blocks)
	out.Text = strings.TrimSpace(strings.Join(texts, "\n"))
	return out
}

type htmlBlock struct {
	list    bool
	ordered bool
	html    string
}

func (r *cellReader) blocks(n *xnode, blocks *[]htmlBlock, texts *[]string) {
	for i := range n.Nodes {
		c := &n.Nodes[i]
		switch {
		case c.is("p"):
			h, t := r.paragraph(c)
			*texts = append(*texts, t)
			numID := ""
			if pr := c.child("pPr"); pr != nil {
				if np := pr.child("numPr"); np != nil {
					numID, _ = np.val("numId")
				}
			}
			if numID != "" && numID != "0" {
				*blocks = append(*blocks, htmlBlock{list: true, ordered: r.pkg.ordered[numID], html: h})
			} else {
				*blocks = append(*blocks, htmlBlock{html: h})
			}
		case c.is("tbl"):
			r.out.Problems = append(r.out.Problems, "ada tabel di dalam sel. Pindahkan isinya keluar dari tabel kecil itu")
		case c.is("sdt"):
			if sc := c.child("sdtContent"); sc != nil {
				r.blocks(sc, blocks, texts)
			}
		}
	}
}

// joinBlocks menyusun paragraf menjadi <p>, dan paragraf daftar berurutan
// menjadi <ul>/<ol>. Paragraf kosong di awal dan akhir dibuang.
func joinBlocks(blocks []htmlBlock) string {
	for len(blocks) > 0 && !blocks[0].list && strings.TrimSpace(blocks[0].html) == "" {
		blocks = blocks[1:]
	}
	for len(blocks) > 0 && !blocks[len(blocks)-1].list && strings.TrimSpace(blocks[len(blocks)-1].html) == "" {
		blocks = blocks[:len(blocks)-1]
	}
	if len(blocks) == 1 && !blocks[0].list {
		return blocks[0].html
	}
	var sb strings.Builder
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		if !b.list {
			if strings.TrimSpace(b.html) == "" {
				sb.WriteString("<p><br></p>")
			} else {
				sb.WriteString("<p>" + b.html + "</p>")
			}
			continue
		}
		tag := "ul"
		if b.ordered {
			tag = "ol"
		}
		sb.WriteString("<" + tag + ">")
		for ; i < len(blocks) && blocks[i].list && blocks[i].ordered == b.ordered; i++ {
			sb.WriteString("<li>" + blocks[i].html + "</li>")
		}
		i--
		sb.WriteString("</" + tag + ">")
	}
	return sb.String()
}

// paragraph mengembalikan HTML isi paragraf (tanpa <p>) dan teks polosnya.
func (r *cellReader) paragraph(p *xnode) (string, string) {
	var h, t strings.Builder
	r.inline(p, &h, &t)
	return mergeAdjacentTags(h.String()), t.String()
}

func (r *cellReader) inline(n *xnode, h, t *strings.Builder) {
	for i := range n.Nodes {
		c := &n.Nodes[i]
		switch {
		case c.is("r"):
			r.run(c, h, t)
		case c.is("hyperlink"), c.is("ins"), c.is("smartTag"), c.is("fldSimple"), c.is("customXml"):
			r.inline(c, h, t)
		case c.is("sdt"):
			if sc := c.child("sdtContent"); sc != nil {
				r.inline(sc, h, t)
			}
		case c.isMath("oMath"), c.isMath("oMathPara"):
			latex, un := ommlToLatex(c)
			if len(un) > 0 {
				r.out.Warnings = append(r.out.Warnings, "sebagian rumus memakai bentuk yang belum dikenali ("+strings.Join(uniqueStrings(un), ", ")+"). Periksa tampilannya")
			}
			open, close := `\(`, `\)`
			if c.isMath("oMathPara") {
				open, close = `\[`, `\]`
			}
			h.WriteString(html.EscapeString(open + latex + close))
			t.WriteString(open + latex + close)
		case c.XMLName.Local == "AlternateContent":
			r.alternate(c, h, t)
		}
	}
}

// alternate memilih isi cadangan (Fallback) pada mc:AlternateContent; bila
// berisi bentuk/kotak teks, dilaporkan.
func (r *cellReader) alternate(n *xnode, h, t *strings.Builder) {
	if n.find("txbx") != nil || n.find("txbxContent") != nil {
		r.out.Problems = append(r.out.Problems, "ada kotak teks (text box). Salin isinya ke sel sebagai teks biasa")
		return
	}
	if fb := n.child("Fallback"); fb != nil {
		r.inline(fb, h, t)
		return
	}
	if ch := n.child("Choice"); ch != nil {
		r.inline(ch, h, t)
	}
}

func (r *cellReader) run(rn *xnode, h, t *strings.Builder) {
	var open, close string
	if pr := rn.child("rPr"); pr != nil {
		var tags []string
		if pr.on("b") {
			tags = append(tags, "b")
		}
		if pr.on("i") {
			tags = append(tags, "i")
		}
		if u, ok := pr.val("u"); ok && u != "none" && u != "0" {
			tags = append(tags, "u")
		}
		if pr.on("strike") || pr.on("dstrike") {
			tags = append(tags, "s")
		}
		if va, _ := pr.val("vertAlign"); va == "superscript" {
			tags = append(tags, "sup")
		} else if va == "subscript" {
			tags = append(tags, "sub")
		}
		for _, tg := range tags {
			open += "<" + tg + ">"
		}
		for i := len(tags) - 1; i >= 0; i-- {
			close += "</" + tags[i] + ">"
		}
	}
	var body strings.Builder
	for i := range rn.Nodes {
		c := &rn.Nodes[i]
		switch {
		case c.is("t"):
			body.WriteString(html.EscapeString(c.Text))
			t.WriteString(c.Text)
		case c.is("tab"):
			body.WriteString(" ")
			t.WriteString("\t")
		case c.is("br"), c.is("cr"):
			body.WriteString("<br>")
			t.WriteString("\n")
		case c.is("noBreakHyphen"):
			body.WriteString("-")
			t.WriteString("-")
		case c.is("sym"):
			ch, _ := c.attr("char")
			if s := symbolChar(ch); s != "" {
				body.WriteString(html.EscapeString(s))
				t.WriteString(s)
			} else {
				r.out.Warnings = append(r.out.Warnings, "ada simbol dari font khusus yang tidak bisa dibaca. Ketik ulang simbolnya atau pakai Equation")
			}
		case c.is("drawing"):
			body.WriteString(r.drawing(c))
		case c.is("pict"):
			body.WriteString(r.vml(c))
		case c.is("object"):
			r.out.Problems = append(r.out.Problems, "ada objek tersemat (misalnya rumus MathType atau Equation 3.0). Ketik ulang rumusnya dengan Sisipkan > Persamaan")
		case c.XMLName.Local == "AlternateContent":
			var hh, tt strings.Builder
			r.alternate(c, &hh, &tt)
			body.WriteString(hh.String())
			t.WriteString(tt.String())
		}
	}
	if body.Len() == 0 {
		return
	}
	h.WriteString(open + body.String() + close)
}

// drawing membaca gambar inline. Gambar mengambang (anchor) ditolak karena
// posisinya tidak bisa dipertahankan.
func (r *cellReader) drawing(d *xnode) string {
	if d.child("anchor") != nil {
		r.out.Problems = append(r.out.Problems, `ada gambar yang diatur mengambang. Di Word, klik gambar, pilih Tata Letak, lalu "Sejajar dengan Teks"`)
		return ""
	}
	inline := d.child("inline")
	if inline == nil {
		return ""
	}
	blip := inline.find("blip")
	if blip == nil {
		r.out.Problems = append(r.out.Problems, "ada bentuk atau diagram (bukan gambar). Simpan sebagai gambar PNG lalu sisipkan ulang")
		return ""
	}
	rid, _ := blip.attr("embed")
	if rid == "" {
		rid, _ = blip.attr("link")
	}
	// Gambar dari templat unduhan yang tidak diganti: pakai Media lama.
	if dp := inline.child("docPr"); dp != nil {
		if desc, _ := dp.attr("descr"); desc != "" {
			if sum, err := r.pkg.imageSum(rid); err == nil {
				if id, same := mediaRefFromSum(desc, sum); same {
					r.out.MediaRefs = append(r.out.MediaRefs, id)
					return question.ImageHTML(id)
				}
			}
		}
	}
	idx, err := r.pkg.image(rid)
	if err != nil {
		r.out.Problems = append(r.out.Problems, err.Error())
		return ""
	}
	r.out.Images = append(r.out.Images, idx)
	width := ""
	if ext := inline.child("extent"); ext != nil {
		if cx, ok := ext.attr("cx"); ok {
			if emu, err := strconv.ParseInt(cx, 10, 64); err == nil && emu > 0 {
				width = fmt.Sprintf(` width="%d"`, emu/9525)
			}
		}
	}
	return fmt.Sprintf(`<img data-word-img="%d" alt=""%s>`, idx, width)
}

// vml membaca gambar format lama (w:pict/v:imagedata).
func (r *cellReader) vml(p *xnode) string {
	img := p.find("imagedata")
	if img == nil {
		r.out.Problems = append(r.out.Problems, "ada bentuk gambar lama yang tidak bisa dibaca. Sisipkan ulang sebagai gambar PNG atau JPG")
		return ""
	}
	rid, _ := img.attr("id")
	idx, err := r.pkg.image(rid)
	if err != nil {
		r.out.Problems = append(r.out.Problems, err.Error())
		return ""
	}
	r.out.Images = append(r.out.Images, idx)
	return fmt.Sprintf(`<img data-word-img="%d" alt="">`, idx)
}

// mergeAdjacentTags menggabungkan run berformat sama yang bersebelahan
// (<b>a</b><b>b</b> menjadi <b>ab</b>).
func mergeAdjacentTags(s string) string {
	for _, tg := range []string{"b", "i", "u", "s", "sup", "sub"} {
		s = strings.ReplaceAll(s, "</"+tg+"><"+tg+">", "")
	}
	return s
}

// symbolChar memetakan karakter font Symbol (w:sym) yang umum.
func symbolChar(hex string) string {
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return ""
	}
	if v >= 0xF000 {
		v -= 0xF000
	}
	m := map[uint64]string{
		0x61: "α", 0x62: "β", 0x63: "χ", 0x64: "δ", 0x65: "ε", 0x66: "φ", 0x67: "γ", 0x68: "η",
		0x69: "ι", 0x6B: "κ", 0x6C: "λ", 0x6D: "μ", 0x6E: "ν", 0x70: "π", 0x71: "θ", 0x72: "ρ",
		0x73: "σ", 0x74: "τ", 0x75: "υ", 0x77: "ω", 0x78: "ξ", 0x79: "ψ", 0x7A: "ζ",
		0x44: "Δ", 0x46: "Φ", 0x47: "Γ", 0x4C: "Λ", 0x50: "Π", 0x51: "Θ", 0x53: "Σ", 0x57: "Ω",
		0xB0: "°", 0xB1: "±", 0xB3: "≥", 0xA3: "≤", 0xB4: "×", 0xB8: "÷", 0xB9: "≠", 0xBB: "≈",
		0xA5: "∞", 0xAE: "→", 0xAC: "←", 0xD6: "√", 0xB6: "∂", 0xCE: "∈", 0xC7: "∩", 0xC8: "∪",
		0xD0: "∠", 0xDE: "⇒", 0xDB: "⇔", 0xB7: "•", 0xD7: "⋅",
	}
	return m[v]
}

// plainText mengambil teks polos dari sebuah node (w:t di dalamnya).
func plainText(n *xnode) string {
	var sb strings.Builder
	var walk func(*xnode)
	walk = func(x *xnode) {
		if x.XMLName.Local == "t" {
			sb.WriteString(x.Text)
		}
		for i := range x.Nodes {
			walk(&x.Nodes[i])
		}
	}
	walk(n)
	return sb.String()
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
