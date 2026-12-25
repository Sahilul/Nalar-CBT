package pc

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Isi cadangan sama dengan cadangan `nalar` di VPS (db.dump, media.tar,
// app_key), jadi sekolah bisa pindah dari VPS ke PC dan sebaliknya.
const (
	isiDB    = "db.dump"
	isiMedia = "media.tar"
	isiKunci = "app_key"
)

// ErrBukanCadangan menandai berkas yang bukan cadangan Nalar atau rusak.
var ErrBukanCadangan = errors.New("berkas ini rusak atau bukan cadangan Nalar")

// Cadangan adalah satu berkas cadangan.
type Cadangan struct {
	Berkas string    `json:"berkas"`
	Nama   string    `json:"nama"`
	Ukuran int64     `json:"ukuran"`
	Waktu  time.Time `json:"waktu"`
}

func daftarCadangan(folder string) []Cadangan {
	isi, _ := filepath.Glob(filepath.Join(folder, "nalar-*.tar"))
	out := make([]Cadangan, 0, len(isi))
	for _, p := range isi {
		if fi, err := os.Stat(p); err == nil {
			out = append(out, Cadangan{Berkas: p, Nama: fi.Name(), Ukuran: fi.Size(), Waktu: fi.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Waktu.After(out[j].Waktu) })
	return out
}

// sisakan menghapus cadangan berlabel tertentu yang paling lama.
func sisakan(folder, label string, jumlah int) {
	n := 0
	for _, c := range daftarCadangan(folder) {
		if !strings.HasSuffix(c.Nama, "-"+label+".tar") {
			continue
		}
		if n++; n > jumlah {
			_ = os.Remove(c.Berkas)
		}
	}
}

// buatCadangan menyimpan database, media, dan kunci server jadi satu berkas.
func (f Folder) buatCadangan(ctx context.Context, p Pengaturan, label string) (string, error) {
	if err := os.MkdirAll(f.cadangan(), 0o750); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(f.cadangan(), ".sedang-dibuat-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	c, err := p.sambung(ctx, namaDB)
	if err != nil {
		return "", err
	}
	var ukuran int64
	err = c.QueryRow(ctx, "SELECT pg_database_size($1)", namaDB).Scan(&ukuran)
	_ = c.Close(ctx)
	if err != nil {
		return "", err
	}
	butuh := uint64(ukuran+2*ukuranFolder(f.media()))/(1<<20) + 300 //nolint:gosec // selalu positif
	if sisa := sisaDiskMB(f.cadangan()); sisa > 0 && sisa < butuh {
		return "", fmt.Errorf("sisa disk %d MB, sedangkan cadangan butuh sekitar %d MB", sisa, butuh)
	}

	dump := filepath.Join(tmp, isiDB)
	if err := f.alat(ctx, p, "pg_dump", "-Fc", "-f", dump, namaDB); err != nil {
		return "", err
	}
	media := filepath.Join(tmp, isiMedia)
	if err := tarMedia(media, f.media()); err != nil {
		return "", fmt.Errorf("salin media: %w", err)
	}
	kunci := filepath.Join(tmp, isiKunci)
	if err := os.WriteFile(kunci, []byte(p.KunciServer+"\n"), 0o600); err != nil {
		return "", err
	}

	nama := "nalar-" + time.Now().Format("20060102-150405")
	if label != "" {
		nama += "-" + label
	}
	hasil := filepath.Join(f.cadangan(), nama+".tar")
	sementara := filepath.Join(tmp, "hasil.tar")
	if err := gabung(sementara, dump, media, kunci); err != nil {
		return "", err
	}
	return hasil, os.Rename(sementara, hasil)
}

func ukuranFolder(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// uidMedia adalah pemilik folder media di image VPS.
const uidMedia = 65532

// tarMedia membungkus folder media dengan awalan media/.
func tarMedia(tujuan, dir string) error {
	return tulisTar(tujuan, func(tw *tar.Writer) error {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return tw.WriteHeader(&tar.Header{Name: "media/", Typeflag: tar.TypeDir, Mode: 0o755, Uid: uidMedia, Gid: uidMedia})
		}
		return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			nama := "media/" + filepath.ToSlash(rel)
			if rel == "." {
				nama = "media"
			}
			if d.IsDir() {
				return tw.WriteHeader(&tar.Header{Name: nama + "/", Typeflag: tar.TypeDir, Mode: 0o755, Uid: uidMedia, Gid: uidMedia})
			}
			if !d.Type().IsRegular() {
				return nil
			}
			return masukkan(tw, p, nama)
		})
	})
}

func gabung(tujuan string, isi ...string) error {
	return tulisTar(tujuan, func(tw *tar.Writer) error {
		for _, p := range isi {
			if err := masukkan(tw, p, filepath.Base(p)); err != nil {
				return err
			}
		}
		return nil
	})
}

func tulisTar(tujuan string, isi func(*tar.Writer) error) error {
	out, err := os.OpenFile(tujuan, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // path sementara sendiri
	if err != nil {
		return err
	}
	tw := tar.NewWriter(out)
	err = isi(tw)
	if e := tw.Close(); err == nil {
		err = e
	}
	if e := out.Sync(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}

func masukkan(tw *tar.Writer, path, nama string) error {
	in, err := os.Open(path) //nolint:gosec // path dari folder data
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{
		Name: nama, Typeflag: tar.TypeReg, Mode: 0o644, Size: fi.Size(), ModTime: fi.ModTime(), Uid: uidMedia, Gid: uidMedia,
	}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, in, fi.Size())
	return err
}

// PeriksaCadangan memastikan berkas berisi ketiga bagian cadangan Nalar.
func PeriksaCadangan(path string) error {
	in, err := os.Open(path) //nolint:gosec // berkas pilihan operator
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	ada := map[string]bool{}
	for tr := tar.NewReader(in); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ErrBukanCadangan
		}
		ada[h.Name] = true
	}
	if !ada[isiDB] || !ada[isiMedia] || !ada[isiKunci] {
		return ErrBukanCadangan
	}
	return nil
}

// bongkar mengeluarkan isi tar ke folder. os.Root menolak path yang keluar dari
// folder itu.
func bongkar(berkas, tujuan, buang string) error {
	in, err := os.Open(berkas) //nolint:gosec // berkas pilihan operator
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := os.MkdirAll(tujuan, 0o750); err != nil {
		return err
	}
	akar, err := os.OpenRoot(tujuan)
	if err != nil {
		return err
	}
	defer func() { _ = akar.Close() }()
	for tr := tar.NewReader(in); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		nama := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(h.Name, "./"), buang), "/")
		if nama == "" || nama == "." {
			continue
		}
		nama = filepath.FromSlash(nama)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := akar.MkdirAll(nama, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if dir := filepath.Dir(nama); dir != "." {
				if err := akar.MkdirAll(dir, 0o750); err != nil {
					return err
				}
			}
			out, err := akar.OpenFile(nama, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr) //nolint:gosec // cadangan milik sekolah sendiri
			if e := out.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		}
	}
}

// pasangCadangan mengganti database, media, dan kunci dengan isi cadangan.
// Nalar harus sudah dimatikan dan database menyala. Data lama baru dibuang
// setelah yang baru terisi penuh.
func (f Folder) pasangCadangan(ctx context.Context, p Pengaturan, berkas string) (Pengaturan, error) {
	if err := PeriksaCadangan(berkas); err != nil {
		return p, err
	}
	tmp := filepath.Join(f.Data, "sedang-dipulihkan")
	_ = os.RemoveAll(tmp)
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := bongkar(berkas, tmp, ""); err != nil {
		return p, err
	}
	kunci, err := os.ReadFile(filepath.Join(tmp, isiKunci))
	if err != nil {
		return p, err
	}
	mediaBaru := filepath.Join(tmp, "media")
	if err := bongkar(filepath.Join(tmp, isiMedia), mediaBaru, "media/"); err != nil {
		return p, fmt.Errorf("bongkar media: %w", err)
	}

	if err := p.jalankanSQL(ctx, "postgres", "DROP DATABASE IF EXISTS nalar_baru WITH (FORCE)", "CREATE DATABASE nalar_baru"); err != nil {
		return p, err
	}
	if err := f.alat(ctx, p, "pg_restore", "-d", "nalar_baru", "--no-owner", "--exit-on-error", "--single-transaction", filepath.Join(tmp, isiDB)); err != nil {
		return p, err
	}

	lama := f.media() + ".lama"
	_ = os.RemoveAll(lama)
	if _, err := os.Stat(f.media()); err == nil {
		if err := os.Rename(f.media(), lama); err != nil {
			return p, fmt.Errorf("ganti media: %w", err)
		}
	}
	kembalikan := func() { _ = os.RemoveAll(f.media()); _ = os.Rename(lama, f.media()) }
	// Disalin, bukan dipindah: berkas baru mewarisi izin folder tujuan.
	if err := os.CopyFS(f.media(), os.DirFS(mediaBaru)); err != nil {
		kembalikan()
		return p, fmt.Errorf("ganti media: %w", err)
	}
	// Kedua ganti nama dalam satu perintah berarti satu transaksi, jadi listrik
	// yang mati di tengahnya tidak menyisakan PC tanpa database.
	if err := p.jalankanSQL(ctx, "postgres",
		"DROP DATABASE IF EXISTS nalar_lama WITH (FORCE)",
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'nalar'",
		"BEGIN; ALTER DATABASE nalar RENAME TO nalar_lama; ALTER DATABASE nalar_baru RENAME TO nalar; COMMIT",
	); err != nil {
		kembalikan()
		return p, err
	}
	p.KunciServer = strings.TrimSpace(string(kunci))
	if err := f.simpan(p); err != nil {
		return p, err
	}
	// Login dan jawaban sementara milik database lama tidak berlaku lagi.
	if err := f.kosongkanRedis(); err != nil {
		return p, fmt.Errorf("kosongkan Redis: %w", err)
	}
	_ = os.RemoveAll(lama)
	_ = p.jalankanSQL(ctx, "postgres", "DROP DATABASE IF EXISTS nalar_lama WITH (FORCE)")
	return p, nil
}

// redisData menyimpan login dan jawaban yang belum dipindahkan ke database.
func (f Folder) redisData() string { return filepath.Join(f.redis(), "appendonlydir") }

// simpanRedis menyalin data Redis ke dir. Redis harus sudah mati.
func (f Folder) simpanRedis(dir string) error {
	if _, err := os.Stat(f.redisData()); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return os.CopyFS(dir, os.DirFS(f.redisData()))
}

// kembalikanRedis memasang lagi salinan dari simpanRedis.
func (f Folder) kembalikanRedis(dir string) error {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := f.kosongkanRedis(); err != nil {
		return err
	}
	return os.CopyFS(f.redisData(), os.DirFS(dir))
}

const redisDibuang = "dibuang-"

// kosongkanRedis mengganti nama folder data Redis lalu menghapusnya, supaya
// data lama tidak terpakai bila penghapusannya terputus di tengah jalan. Sisanya
// dibuang layanan Nalar saat menyala.
func (f Folder) kosongkanRedis() error {
	buang := filepath.Join(f.redis(), redisDibuang+time.Now().Format("20060102-150405.000"))
	if err := os.Rename(f.redisData(), buang); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.RemoveAll(buang)
	return nil
}

func (f Folder) buangSisaRedis() {
	sisa, _ := filepath.Glob(filepath.Join(f.redis(), redisDibuang+"*"))
	for _, d := range sisa {
		_ = os.RemoveAll(d)
	}
}

const (
	labelOtomatis = "otomatis"
	labelUpdate   = "sebelum-update"
	labelPulih    = "sebelum-pulih"
)

// cadanganHarian membuat cadangan otomatis dan menyalinnya ke folder kedua.
func (f Folder) cadanganHarian(ctx context.Context, p Pengaturan) error {
	berkas, err := f.buatCadangan(ctx, p, labelOtomatis)
	if err != nil {
		return err
	}
	sisakan(f.cadangan(), labelOtomatis, 14)
	if p.SalinanCadangan == "" {
		return nil
	}
	if err := salin(berkas, filepath.Join(p.SalinanCadangan, filepath.Base(berkas))); err != nil {
		return fmt.Errorf("salin ke %s: %w", p.SalinanCadangan, err)
	}
	sisakan(p.SalinanCadangan, labelOtomatis, 14)
	return nil
}

func salin(dari, ke string) error {
	in, err := os.Open(dari) //nolint:gosec // path dari pemasangan
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(ke+".sebagian", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // tujuan pilihan operator
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Sync(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(ke + ".sebagian")
		return err
	}
	return os.Rename(ke+".sebagian", ke)
}
