package web

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"path"
	"sync"
)

// StaticFile adalah isi satu aset. Data dan Gzip dipakai bersama oleh semua
// permintaan, jadi tidak boleh diubah.
type StaticFile struct {
	Data []byte
	// Gzip kosong untuk berkas yang sudah terkompresi (font, gambar) dan pada
	// mode development.
	Gzip []byte
}

// bundles menggabungkan berkas halaman ujian. Setiap permintaan yang belum
// terkirim memakan memori di reverse proxy, jadi makin sedikit permintaan per
// siswa, makin banyak siswa yang bisa membuka halaman bersamaan. KaTeX dipisah
// karena baru dimuat exam.js setelah siswa masuk.
var bundles = map[string][]string{
	"ujian.css":     {"vendor/katex/katex.min.css", "exam.css"},
	"ujian.js":      {"antre.js", "exam.js"},
	"matematika.js": {"vendor/katex/katex.min.js", "vendor/katex/auto-render.min.js"},
}

func readBundle(root fs.FS, name string) ([]byte, error) {
	var out []byte
	for _, part := range bundles[name] {
		data, err := fs.ReadFile(root, part)
		if err != nil {
			return nil, err
		}
		if path.Ext(part) == ".css" {
			// Alamat font ditulis relatif terhadap letak berkas asalnya.
			if dir := path.Dir(part); dir != "." {
				data = bytes.ReplaceAll(data, []byte("url(fonts/"), []byte("url("+dir+"/fonts/"))
			}
			out = append(append(out, data...), '\n')
			continue
		}
		out = append(append(out, data...), "\n;\n"...)
	}
	return out, nil
}

// embedded menyimpan satu salinan tiap aset. embed.FS.ReadFile menyalin isi
// berkas setiap dipanggil: ketika ribuan siswa membuka halaman bersamaan lewat
// jalur lambat, salinan yang belum terkirim menumpuk sampai memori server habis.
var embedded = sync.OnceValue(func() map[string]StaticFile {
	files := map[string]StaticFile{}
	root, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	for name := range bundles {
		data, err := readBundle(root, name)
		if err != nil {
			panic(err)
		}
		files[name] = StaticFile{Data: data, Gzip: compress(name, data)}
	}
	err = fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		files[name] = StaticFile{Data: data, Gzip: compress(name, data)}
		return nil
	})
	if err != nil {
		panic(err)
	}
	return files
})

// ReadStatic mengembalikan aset name, misalnya "app.css" atau "ujian.js".
func ReadStatic(name string) (StaticFile, bool) {
	if DiskStatic() {
		read := fs.ReadFile
		if _, ok := bundles[name]; ok {
			read = readBundle
		}
		data, err := read(StaticFS(), name)
		return StaticFile{Data: data}, err == nil
	}
	f, ok := embedded()[name]
	return f, ok
}

func compress(name string, data []byte) []byte {
	switch path.Ext(name) {
	case ".css", ".js", ".svg", ".ttf":
	default:
		return nil
	}
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil
	}
	if _, err := w.Write(data); err != nil {
		return nil
	}
	if err := w.Close(); err != nil || buf.Len() >= len(data) {
		return nil
	}
	return bytes.Clone(buf.Bytes())
}
