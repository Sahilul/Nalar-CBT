package pc

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSidLayanan(t *testing.T) {
	// SID TrustedInstaller sama di semua Windows.
	const mau = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
	if got := sidLayanan("TrustedInstaller"); got != mau {
		t.Fatalf("sidLayanan = %s, mau %s", got, mau)
	}
}

func tulis(t *testing.T, path, isi string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(isi), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCadanganBolakBalik(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "media")
	isi := map[string]string{
		"soal/gambar satu.png": "gambar",
		"foto/é.jpg":           strings.Repeat("x", 100_000),
		"kosong.txt":           "",
	}
	for n, v := range isi {
		tulis(t, filepath.Join(media, filepath.FromSlash(n)), v)
	}
	dump, kunci := filepath.Join(dir, isiDB), filepath.Join(dir, isiKunci)
	tulis(t, dump, "isi database")
	tulis(t, kunci, "kunci")
	mtar := filepath.Join(dir, isiMedia)
	if err := tarMedia(mtar, media); err != nil {
		t.Fatal(err)
	}
	semua := filepath.Join(dir, "nalar-20260101-000000.tar")
	if err := gabung(semua, dump, mtar, kunci); err != nil {
		t.Fatal(err)
	}
	if err := PeriksaCadangan(semua); err != nil {
		t.Fatal(err)
	}

	keluar := filepath.Join(dir, "keluar")
	if err := bongkar(semua, keluar, ""); err != nil {
		t.Fatal(err)
	}
	hasil := filepath.Join(dir, "hasil")
	if err := bongkar(filepath.Join(keluar, isiMedia), hasil, "media/"); err != nil {
		t.Fatal(err)
	}
	for n, v := range isi {
		b, err := os.ReadFile(filepath.Join(hasil, filepath.FromSlash(n)))
		if err != nil || string(b) != v {
			t.Errorf("%s tidak kembali utuh: %v", n, err)
		}
	}
}

func TestCadanganTerpotongDitolak(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, n := range []string{isiDB, isiMedia, isiKunci} {
		p := filepath.Join(dir, n)
		tulis(t, p, strings.Repeat(n, 5000))
		paths = append(paths, p)
	}
	utuh := filepath.Join(dir, "utuh.tar")
	if err := gabung(utuh, paths...); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(utuh)
	if err != nil {
		t.Fatal(err)
	}
	for nama, potongan := range map[string][]byte{
		"terpotong": b[:len(b)/2], "bukan tar": []byte("halo"), "kosong": nil,
	} {
		p := filepath.Join(dir, "rusak.tar")
		tulis(t, p, string(potongan))
		if err := PeriksaCadangan(p); !errors.Is(err, ErrBukanCadangan) {
			t.Errorf("%s: err = %v, mau ErrBukanCadangan", nama, err)
		}
	}
}

func TestBongkarMenolakKeluarFolder(t *testing.T) {
	dir := t.TempDir()
	jahat := filepath.Join(dir, "jahat.txt")
	tulis(t, jahat, "x")
	berkas := filepath.Join(dir, "jahat.tar")
	if err := tulisTar(berkas, func(tw *tar.Writer) error { return masukkan(tw, jahat, "media/../../luar.txt") }); err != nil {
		t.Fatal(err)
	}
	if err := bongkar(berkas, filepath.Join(dir, "a", "b"), "media/"); err == nil {
		t.Fatal("path keluar folder diterima")
	}
	if _, err := os.Stat(filepath.Join(dir, "luar.txt")); err == nil {
		t.Fatal("berkas ditulis di luar folder tujuan")
	}
}

func TestSisakanHanyaLabelSendiri(t *testing.T) {
	dir := t.TempDir()
	for i, n := range []string{"nalar-1-otomatis.tar", "nalar-2-otomatis.tar", "nalar-3-otomatis.tar", "nalar-0.tar"} {
		p := filepath.Join(dir, n)
		tulis(t, p, "x")
		w := time.Unix(int64(1000+i), 0)
		if err := os.Chtimes(p, w, w); err != nil {
			t.Fatal(err)
		}
	}
	sisakan(dir, labelOtomatis, 2)
	var sisa []string
	for _, c := range daftarCadangan(dir) {
		sisa = append(sisa, c.Nama)
	}
	if got := strings.Join(sisa, " "); got != "nalar-0.tar nalar-3-otomatis.tar nalar-2-otomatis.tar" {
		t.Fatalf("sisa = %s", got)
	}
}

func TestPilihRilis(t *testing.T) {
	jam := func(n int) time.Time { return time.Unix(int64(n)*3600, 0) }
	setup := []berkasRilis{{Nama: NamaInstaller, Sidik: "sha256:ab"}}
	semua := []rilis{
		{Tag: "pc-uji", Uji: true, Dibuat: jam(90), Lampiran: setup},
		{Tag: "pc-tanpa-berkas", Dibuat: jam(80)},
		{Tag: "v-lain", Dibuat: jam(70), Lampiran: setup},
		{Tag: "pc-baru", Dibuat: jam(60), Lampiran: setup},
		{Tag: "pc-tengah", Dibuat: jam(50), Lampiran: setup},
		{Tag: "pc-lama", Dibuat: jam(10), Lampiran: setup},
	}
	if b := pilihRilis(semua, "lama", jam(10)); !b.Ada || b.Versi != "baru" {
		t.Errorf("dari versi lama: %+v", b)
	}
	if b := pilihRilis(semua, "baru", jam(60)); b.Ada {
		t.Errorf("versi terbaru masih ditawari: %+v", b)
	}
	if b := pilihRilis(semua, "percobaan", jam(75)); b.Ada {
		t.Errorf("ditawari turun versi: %+v", b)
	}
}

func TestPengaturanBaru(t *testing.T) {
	f := Folder{Program: t.TempDir(), Data: t.TempDir()}
	p, err := pengaturanBaru()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.simpan(p); err != nil {
		t.Fatal(err)
	}
	got, err := f.baca()
	if err != nil || got != p {
		t.Fatalf("pengaturan berubah setelah disimpan: %v", err)
	}
	cfg, err := p.konfigurasi(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AppKey) != 32 || cfg.HTTPSOnly() || cfg.HTTP.LANAddress != "auto" {
		t.Fatalf("konfigurasi salah: kunci %d byte, https %v, lan %q", len(cfg.AppKey), cfg.HTTPSOnly(), cfg.HTTP.LANAddress)
	}
	lain, err := pengaturanBaru()
	if err != nil {
		t.Fatal(err)
	}
	if lain.SandiDB == p.SandiDB || lain.KunciServer == p.KunciServer || len(p.SandiDB) != 32 {
		t.Fatal("rahasia tidak acak")
	}
}

func TestLogBerputar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log", "nalar.log")
	l := &logBerputar{path: path}
	defer func() { _ = l.Close() }()
	baris := bytes.Repeat([]byte("a"), 1<<20)
	for range 12 {
		if _, err := l.Write(baris); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{path, path + ".lama"} {
		if fi, err := os.Stat(p); err != nil || fi.Size() > batasLog+int64(len(baris)) {
			t.Errorf("%s: %v", filepath.Base(p), err)
		}
	}
}

func TestPortBebas(t *testing.T) {
	p, err := cariPort("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if !portBebas("127.0.0.1", p) {
		t.Fatalf("port %d yang baru dilepas dianggap terpakai", p)
	}
}

func TestDataRedisKembaliUtuh(t *testing.T) {
	f := Folder{Data: t.TempDir()}
	aof := filepath.Join(f.redisData(), "appendonly.aof.1.incr.aof")
	tulis(t, aof, "jawaban")
	simpanan := filepath.Join(f.Data, "simpanan")
	if err := f.simpanRedis(simpanan); err != nil {
		t.Fatal(err)
	}
	tulis(t, aof, "versi baru")
	if err := f.kembalikanRedis(simpanan); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(aof); err != nil || string(b) != "jawaban" {
		t.Errorf("isi %q, err %v", b, err)
	}
	// Tanpa simpanan, data yang ada tidak boleh hilang.
	if err := f.kembalikanRedis(filepath.Join(f.Data, "tidak-ada")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(aof); err != nil {
		t.Error("data Redis terhapus padahal tidak ada simpanannya")
	}
	if err := f.kosongkanRedis(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.redisData()); !os.IsNotExist(err) {
		t.Error("data Redis belum dikosongkan")
	}
}
