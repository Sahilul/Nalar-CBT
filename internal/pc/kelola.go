package pc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"nalar/internal/lan"
)

// Keadaan layanan Windows.
const (
	KeadaanMenyala = "menyala"
	KeadaanMati    = "mati"
	KeadaanBeralih = "beralih"
	KeadaanKosong  = "belum-terpasang"
	KeadaanTanya   = "tidak-diketahui"
)

// ErrAdaSiswa berarti perintah ditahan karena ada siswa yang sedang ujian.
var ErrAdaSiswa = errors.New("ada siswa yang sedang mengerjakan ujian")

var errHanyaWindows = errors.New("perintah ini hanya untuk Windows")

// Status adalah keadaan Nalar untuk panel pengelola.
type Status struct {
	Versi            string       `json:"versi"`
	Keadaan          string       `json:"keadaan"`
	Sehat            bool         `json:"sehat"`
	Masalah          string       `json:"masalah,omitempty"`
	Port             int          `json:"port"`
	Alamat           string       `json:"alamat"`
	AlamatAdmin      string       `json:"alamat_admin"`
	Pilihan          string       `json:"pilihan_alamat,omitempty"`
	Jaringan         []lan.Alamat `json:"jaringan"`
	QR               string       `json:"qr,omitempty"`
	Siswa            int          `json:"siswa"`
	CadanganTerakhir string       `json:"cadangan_terakhir,omitempty"`
	FolderCadangan   string       `json:"folder_cadangan"`
	SalinanCadangan  string       `json:"salinan_cadangan,omitempty"`
	FolderLog        string       `json:"folder_log"`
	BolehTidur       bool         `json:"boleh_tidur"`
	SisaDiskMB       uint64       `json:"sisa_disk_mb"`
}

func situs(host string, port int) string {
	if port == 80 {
		return "http://" + host
	}
	return "http://" + host + ":" + strconv.Itoa(port)
}

func (p Pengaturan) sehat(ctx context.Context) bool {
	ctx, batal := context.WithTimeout(ctx, 4*time.Second)
	defer batal()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, situs("127.0.0.1", p.Port)+"/healthz", nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// Status membaca keadaan Nalar sekarang.
func (f Folder) Status(ctx context.Context, versi string) (Status, error) {
	st := Status{Versi: versi, Keadaan: keadaanLayanan(layananNalar), FolderCadangan: f.cadangan(), FolderLog: f.log(), Jaringan: lan.Daftar()}
	p, err := f.baca()
	if err != nil {
		return st, fmt.Errorf("baca pengaturan: %w", err)
	}
	st.Port, st.Pilihan, st.BolehTidur, st.SalinanCadangan = p.Port, p.Alamat, p.BolehTidur, p.SalinanCadangan
	st.AlamatAdmin = situs("localhost", p.Port) + "/dapur"
	st.SisaDiskMB = sisaDiskMB(f.Data)
	if ip := lan.Pilih(p.Alamat); ip != "" {
		st.Alamat = situs(ip, p.Port)
		if png, err := qrcode.Encode(st.Alamat+"/", qrcode.Medium, 360); err == nil {
			st.QR = base64.StdEncoding.EncodeToString(png)
		}
	}
	if c := daftarCadangan(f.cadangan()); len(c) > 0 {
		st.CadanganTerakhir = c[0].Waktu.Format(time.RFC3339)
	}
	if st.Keadaan == KeadaanMenyala {
		st.Sehat = p.sehat(ctx)
		if st.Sehat {
			st.Siswa, _ = p.siswaAktif(ctx)
		}
	}
	if !st.Sehat {
		if b, err := os.ReadFile(f.galat()); err == nil {
			st.Masalah = strings.TrimSpace(string(b))
		}
	}
	return st, nil
}

// tahanBilaUjian mengembalikan ErrAdaSiswa bila ada siswa yang mengerjakan.
func (p Pengaturan) tahanBilaUjian(ctx context.Context, paksa bool) error {
	if paksa || !p.sehat(ctx) {
		return nil
	}
	n, err := p.siswaAktif(ctx)
	if err != nil || n == 0 {
		return nil //nolint:nilerr // database yang tidak terbaca tidak boleh mengunci operator
	}
	return fmt.Errorf("%w: %d orang", ErrAdaSiswa, n)
}

const batasSehat = 4 * time.Minute

func (f Folder) tungguSehat(ctx context.Context, p Pengaturan) error {
	batas := time.Now().Add(batasSehat)
	mati := 0
	for !p.sehat(ctx) {
		// Windows menghidupkan ulang layanan yang berhenti; tiga kali berturut
		// tanpa berhasil dianggap gagal.
		if keadaanLayanan(layananNalar) == KeadaanMati {
			if mati++; mati > 60 {
				break
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(batas) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if p.sehat(ctx) {
		return nil
	}
	return f.belumMenyala("tidak ada keterangan")
}

// belumMenyala memakai sebab yang dicatat layanan Nalar, atau cadangan bila
// layanannya belum sempat mencatat.
func (f Folder) belumMenyala(cadangan string) error {
	if b, err := os.ReadFile(f.galat()); err == nil {
		cadangan = strings.TrimSpace(string(b))
	}
	return fmt.Errorf("Nalar belum menyala: %s", cadangan) //nolint:staticcheck // nama produk
}

// Mulai menyalakan database dan Nalar, lalu menunggu sampai bisa dibuka.
func (f Folder) Mulai(ctx context.Context) error {
	p, err := f.baca()
	if err != nil {
		return err
	}
	_ = os.Remove(f.galat())
	if err := mulaiLayanan(ctx, layananDB); err != nil {
		return err
	}
	if err := mulaiLayanan(ctx, layananNalar); err != nil {
		return f.belumMenyala(err.Error())
	}
	return f.tungguSehat(ctx, p)
}

// Berhenti mematikan Nalar. Database dibiarkan menyala bila dbJuga false.
func (f Folder) Berhenti(ctx context.Context, paksa, dbJuga bool) error {
	p, err := f.baca()
	if err != nil {
		return err
	}
	if err := p.tahanBilaUjian(ctx, paksa); err != nil {
		return err
	}
	if err := hentikanLayanan(ctx, layananNalar); err != nil {
		return err
	}
	if !dbJuga {
		return nil
	}
	return hentikanLayanan(ctx, layananDB)
}

// GantiPort memindahkan situs ke port lain.
func (f Folder) GantiPort(ctx context.Context, port int, paksa bool) error {
	p, err := f.baca()
	if err != nil {
		return err
	}
	if port == p.Port {
		return nil
	}
	if port < 1 || port > 65535 || port == p.PortDB || port == p.PortRedis {
		return fmt.Errorf("port %d tidak bisa dipakai", port)
	}
	if !portBebas("0.0.0.0", port) {
		return fmt.Errorf("port %d sedang dipakai program lain", port)
	}
	if err := f.Berhenti(ctx, paksa, false); err != nil {
		return err
	}
	lama := p.Port
	p.Port = port
	if err := f.simpan(p); err != nil {
		return err
	}
	if err := f.Mulai(ctx); err != nil {
		p.Port = lama
		_ = f.simpan(p)
		_ = hentikanLayanan(ctx, layananNalar)
		return errors.Join(err, f.Mulai(ctx))
	}
	return nil
}

// Atur mengubah pilihan operator. Pilihan alamat dan tidur berlaku setelah
// Nalar dinyalakan ulang.
func (f Folder) Atur(ctx context.Context, kunci, nilai string) error {
	p, err := f.baca()
	if err != nil {
		return err
	}
	switch kunci {
	case "alamat":
		if nilai != "" && lan.Pilih(nilai) != nilai {
			return fmt.Errorf("%s bukan alamat PC ini", nilai)
		}
		p.Alamat = nilai
	case "boleh-tidur":
		if p.BolehTidur, err = strconv.ParseBool(nilai); err != nil {
			return fmt.Errorf("boleh-tidur: isi true atau false")
		}
	case "salinan-cadangan":
		if nilai != "" {
			if fi, err := os.Stat(nilai); err != nil || !fi.IsDir() {
				return fmt.Errorf("folder %s tidak ada", nilai)
			}
			if err := izinkanSalinan(ctx, nilai); err != nil {
				return fmt.Errorf("folder %s tidak bisa ditulisi: %w", nilai, err)
			}
		}
		p.SalinanCadangan = nilai
	default:
		return fmt.Errorf("pilihan %q tidak dikenal", kunci)
	}
	return f.simpan(p)
}

// Cadangkan membuat cadangan sekarang juga.
func (f Folder) Cadangkan(ctx context.Context, label string) (string, error) {
	p, err := f.baca()
	if err != nil {
		return "", err
	}
	if err := mulaiLayanan(ctx, layananDB); err != nil && !errors.Is(err, errHanyaWindows) {
		return "", err
	}
	if err := p.tungguDB(ctx, 2*time.Minute); err != nil {
		return "", err
	}
	return f.buatCadangan(ctx, p, label)
}

// DaftarCadangan mengembalikan cadangan yang tersimpan, terbaru lebih dulu.
func (f Folder) DaftarCadangan() []Cadangan { return daftarCadangan(f.cadangan()) }

// Pulihkan mengganti semua data dengan isi cadangan. Data sekarang dicadangkan
// lebih dulu dan dipasang lagi bila hasilnya tidak bisa menyala.
func (f Folder) Pulihkan(ctx context.Context, berkas string, paksa bool) (aman string, err error) {
	if err := PeriksaCadangan(berkas); err != nil {
		return "", err
	}
	p, err := f.baca()
	if err != nil {
		return "", err
	}
	if err := p.tahanBilaUjian(ctx, paksa); err != nil {
		return "", err
	}
	// Dimatikan sebelum dicadangkan, supaya jawaban yang masuk belakangan tidak
	// tertinggal bila data lama harus dikembalikan.
	if err := hentikanLayanan(ctx, layananNalar); err != nil {
		return "", err
	}
	redisLama := filepath.Join(f.Data, "redis-sebelum-pulih")
	_ = os.RemoveAll(redisLama)
	defer func() { _ = os.RemoveAll(redisLama) }()
	if aman, err = f.Cadangkan(ctx, labelPulih); err == nil {
		err = f.simpanRedis(redisLama)
	}
	if err != nil {
		return "", errors.Join(fmt.Errorf("cadangan pengaman gagal, data tidak diubah: %w", err), f.Mulai(ctx))
	}
	baru, err := f.pasangCadangan(ctx, p, berkas)
	if err != nil {
		return aman, errors.Join(fmt.Errorf("pemulihan gagal, data yang lama tidak berubah: %w", err), f.Mulai(ctx))
	}
	if err := f.Mulai(ctx); err != nil {
		_ = hentikanLayanan(ctx, layananNalar)
		_, e := f.pasangCadangan(ctx, baru, aman)
		if e == nil {
			e = f.kembalikanRedis(redisLama)
		}
		if e != nil {
			return aman, errors.Join(err, fmt.Errorf("data sebelumnya ada di %s: %w", aman, e))
		}
		return aman, errors.Join(fmt.Errorf("cadangan itu tidak bisa dijalankan versi ini, data yang lama dikembalikan: %w", err), f.Mulai(ctx))
	}
	sisakan(f.cadangan(), labelPulih, 5)
	return aman, nil
}

// berkasProgram diganti setiap update dan disimpan untuk kembali ke versi lama.
var berkasProgram = []string{"nalar-pc" + namaExe, "Pengelola Nalar CBT" + namaExe}

// versiLama mencatat apa yang dipasang lagi bila update gagal.
type versiLama struct {
	Cadangan string `json:"cadangan"`
}

func (f Folder) catatanLama() string { return filepath.Join(f.versiLama(), "catatan.json") }

func (f Folder) redisLama() string { return filepath.Join(f.versiLama(), "redis") }

// SebelumGanti dipanggil installer sebelum menimpa program: mematikan Nalar,
// mencadangkan data, menyimpan program lama, lalu mematikan database.
func (f Folder) SebelumGanti(ctx context.Context, paksa bool) error {
	p, err := f.baca()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := f.Berhenti(ctx, paksa, false); err != nil {
		return err
	}
	_ = os.RemoveAll(f.versiLama())
	if f.bisaKembali(ctx, p) {
		if err := f.simpanVersiLama(ctx); err != nil {
			_ = os.RemoveAll(f.versiLama())
			return fmt.Errorf("cadangan sebelum update gagal: %w", err)
		}
	}
	return hentikanLayanan(ctx, layananDB)
}

// bisaKembali bernilai false bila pemasangan lama sudah rusak. Memasang ulang
// justru memperbaikinya, jadi tidak boleh tertahan karena tidak bisa
// dicadangkan.
func (f Folder) bisaKembali(ctx context.Context, p Pengaturan) bool {
	if _, err := os.Stat(f.nalar()); err != nil || !f.dbAda() {
		return false
	}
	return mulaiLayanan(ctx, layananDB) == nil && p.tungguDB(ctx, time.Minute) == nil
}

func (f Folder) simpanVersiLama(ctx context.Context) error {
	berkas, err := f.Cadangkan(ctx, labelUpdate)
	if err != nil {
		return err
	}
	sisakan(f.cadangan(), labelUpdate, 5)
	if err := os.MkdirAll(f.versiLama(), 0o750); err != nil {
		return err
	}
	for _, n := range berkasProgram {
		if err := salin(filepath.Join(f.Program, n), filepath.Join(f.versiLama(), n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := f.simpanRedis(f.redisLama()); err != nil {
		return err
	}
	b, err := json.Marshal(versiLama{Cadangan: berkas})
	if err != nil {
		return err
	}
	return os.WriteFile(f.catatanLama(), b, 0o600)
}

// Siapkan dipanggil installer setelah berkas program terpasang, baik pasang
// baru maupun update. Bila update tidak bisa menyala, program dan data lama
// dipasang lagi.
func (f Folder) Siapkan(ctx context.Context, lapor func(string)) error {
	err := f.siapkan(ctx, lapor)
	if err == nil {
		_ = os.RemoveAll(f.versiLama())
		return nil
	}
	b, e := os.ReadFile(f.catatanLama())
	if e != nil {
		return err
	}
	var lama versiLama
	if e := json.Unmarshal(b, &lama); e != nil {
		return err
	}
	lapor("Versi baru tidak menyala. Kembali ke versi lama")
	if e := f.kembali(ctx, lama); e != nil {
		return fmt.Errorf("update gagal: %w. Kembali ke versi lama juga gagal: %w. Data aman di %s", err, e, lama.Cadangan)
	}
	return fmt.Errorf("update dibatalkan dan versi lama sudah menyala lagi. Penyebabnya: %w", err)
}

func (f Folder) kembali(ctx context.Context, lama versiLama) error {
	if err := hentikanLayanan(ctx, layananNalar); err != nil {
		return err
	}
	for _, n := range berkasProgram {
		dari, ke := filepath.Join(f.versiLama(), n), filepath.Join(f.Program, n)
		if _, err := os.Stat(dari); err != nil {
			continue
		}
		// Program yang sedang berjalan bisa diganti namanya tetapi tidak bisa
		// ditimpa.
		_ = os.Remove(ke + ".gagal")
		if err := os.Rename(ke, ke+".gagal"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := salin(dari, ke); err != nil {
			return err
		}
	}
	p, err := f.baca()
	if err != nil {
		return err
	}
	if err := mulaiLayanan(ctx, layananDB); err != nil {
		return err
	}
	if err := p.tungguDB(ctx, 2*time.Minute); err != nil {
		return err
	}
	if _, err := f.pasangCadangan(ctx, p, lama.Cadangan); err != nil {
		return err
	}
	if err := f.kembalikanRedis(f.redisLama()); err != nil {
		return err
	}
	if err := f.Mulai(ctx); err != nil {
		return err
	}
	return os.RemoveAll(f.versiLama())
}

func (f Folder) siapkan(ctx context.Context, lapor func(string)) error {
	for _, n := range berkasProgram {
		_ = os.Remove(filepath.Join(f.Program, n+".gagal"))
	}
	// Akun layanan baru dikenal Windows setelah layanannya terdaftar, dan izin
	// folder memakai akun itu.
	lapor("Mendaftarkan layanan Windows")
	if err := f.pasangLayanan(ctx); err != nil {
		return err
	}
	lapor("Menyiapkan folder data")
	if err := f.siapkanFolder(ctx); err != nil {
		return err
	}
	p, err := f.baca()
	switch {
	case errors.Is(err, os.ErrNotExist) && f.dbAda():
		return fmt.Errorf("database ada tetapi %s hilang. Pasang lagi berkas itu dari salinan", f.pengaturan())
	case errors.Is(err, os.ErrNotExist):
		if p, err = pengaturanBaru(); err != nil {
			return err
		}
		if err := f.simpan(p); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	if f.dbAda() {
		if err := f.cekVersiDB(); err != nil {
			return err
		}
	} else {
		lapor("Membuat database")
		if err := f.buatDB(ctx, p); err != nil {
			return err
		}
		if err := f.kunciFolderDB(ctx); err != nil {
			return err
		}
	}
	if err := f.aturDB(p); err != nil {
		return err
	}
	lapor("Menyalakan database")
	if err := mulaiLayanan(ctx, layananDB); err != nil {
		return err
	}
	if err := p.tungguDB(ctx, 3*time.Minute); err != nil {
		return err
	}
	if err := p.pastikanDB(ctx); err != nil {
		return err
	}
	lapor("Menyalakan Nalar CBT")
	return f.Mulai(ctx)
}

// Copot mematikan dan menghapus layanan. Data hanya dihapus bila diminta.
func (f Folder) Copot(ctx context.Context, hapusData bool) error {
	if err := errors.Join(hentikanLayanan(ctx, layananNalar), hentikanLayanan(ctx, layananDB)); err != nil {
		return err
	}
	if err := f.copotLayanan(ctx); err != nil {
		return err
	}
	if !hapusData {
		return nil
	}
	return os.RemoveAll(f.Data)
}
