// Command pc (nalar-pc.exe) menjalankan dan mengelola Nalar CBT di satu PC
// Windows. Dipakai installer, panel pengelola, dan layanan Windows.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	_ "time/tzdata"

	"nalar/internal/pc"
)

// version dan waktu (detik Unix commit) diisi saat build.
var (
	version = "dev"
	waktu   = "0"
)

// Kode keluar yang dibaca installer dan panel.
const (
	kodeGagal    = 1
	kodeAdaSiswa = 3
)

func main() {
	if err := jalankan(os.Args[1:]); err != nil {
		tulisHasil("gagal", err.Error())
		fmt.Fprintln(os.Stderr, "Gagal:", err)
		if errors.Is(err, pc.ErrAdaSiswa) {
			os.Exit(kodeAdaSiswa)
		}
		os.Exit(kodeGagal)
	}
}

// berkasHasil diisi --hasil: installer tidak bisa membaca keluaran program,
// jadi pesannya ditulis ke berkas.
var berkasHasil string

func tulisHasil(keadaan, pesan string) {
	if berkasHasil != "" {
		_ = os.WriteFile(berkasHasil, []byte(keadaan+"\n"+pesan+"\n"), 0o600) //nolint:gosec // path dari installer
	}
}

func lapor(pesan string) {
	fmt.Println(pesan)
	tulisHasil("jalan", pesan)
}

func cetak(v any) error {
	e := json.NewEncoder(os.Stdout)
	return e.Encode(v)
}

func bantuan() {
	fmt.Print(`Pemakaian: nalar-pc <perintah>

  status               keadaan Nalar (JSON)
  mulai                nyalakan Nalar
  berhenti             matikan Nalar
  restart              matikan lalu nyalakan lagi
  port <nomor>         ganti port situs
  atur <nama> <nilai>  alamat, boleh-tidur, salinan-cadangan
  cadangkan            simpan database dan media jadi satu berkas
  daftar-cadangan      cadangan yang tersimpan (JSON)
  pulihkan <berkas>    ganti semua data dengan isi cadangan
  password             buat password admin baru
  cek-update           cari versi baru (JSON)
  unduh-update         unduh installer versi baru
  jalan                jalankan di jendela ini, untuk mencari masalah
  versi                versi program

--paksa melanjutkan walau ada siswa yang sedang mengerjakan.
`)
}

func jalankan(args []string) error {
	if len(args) == 0 {
		bantuan()
		return nil
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	paksa := fs.Bool("paksa", false, "lanjutkan walau ada siswa yang mengerjakan")
	hapusData := fs.Bool("hapus-data", false, "hapus juga database, media, dan cadangan")
	program := fs.String("folder", "", "folder program Nalar")
	fs.StringVar(&berkasHasil, "hasil", "", "berkas untuk menulis hasil")
	// Pilihan boleh ditulis sebelum atau sesudah isian perintah.
	var isian, pilihan []string
	for i := 1; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			pilihan = append(pilihan, args[i])
		} else {
			isian = append(isian, args[i])
		}
	}
	if err := fs.Parse(pilihan); err != nil {
		return err
	}
	perlu := func(n int) error {
		if len(isian) < n {
			return fmt.Errorf("perintah %s kurang isian", args[0])
		}
		return nil
	}

	f, err := pc.FolderBawaan()
	if err != nil {
		return err
	}
	if *program != "" {
		f.Program = *program
	}
	ctx, henti := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer henti()

	switch args[0] {
	case "versi":
		fmt.Println(version)
	case "layanan":
		return pc.Layanan(f, version)
	case "jalan":
		return pc.Jalankan(ctx, f, version, os.Stdout)
	case "status":
		st, err := f.Status(ctx, version)
		if err != nil {
			st.Masalah = err.Error()
		}
		return cetak(st)
	case "mulai":
		lapor("Menyalakan Nalar CBT")
		return f.Mulai(ctx)
	case "berhenti":
		return f.Berhenti(ctx, *paksa, false)
	case "restart":
		if err := f.Berhenti(ctx, *paksa, false); err != nil {
			return err
		}
		return f.Mulai(ctx)
	case "port":
		if err := perlu(1); err != nil {
			return err
		}
		n, err := strconv.Atoi(isian[0])
		if err != nil {
			return fmt.Errorf("%q bukan nomor port", isian[0])
		}
		return f.GantiPort(ctx, n, *paksa)
	case "atur":
		if err := perlu(1); err != nil {
			return err
		}
		return f.Atur(ctx, isian[0], strings.Join(isian[1:], " "))
	case "cadangkan":
		berkas, err := f.Cadangkan(ctx, "")
		if err != nil {
			return err
		}
		fmt.Println(berkas)
	case "daftar-cadangan":
		return cetak(f.DaftarCadangan())
	case "pulihkan":
		if err := perlu(1); err != nil {
			return err
		}
		aman, err := f.Pulihkan(ctx, isian[0], *paksa)
		if err != nil {
			return err
		}
		fmt.Println(aman)
	case "password":
		pengguna, sandi, err := f.ResetAdmin(ctx)
		if err != nil {
			return err
		}
		return cetak(map[string]string{"pengguna": pengguna, "password": sandi})
	case "cek-update":
		b, err := pc.CekUpdate(ctx, version, waktu)
		if err != nil {
			return err
		}
		return cetak(b)
	case "unduh-update":
		b, err := pc.CekUpdate(ctx, version, waktu)
		if err != nil {
			return err
		}
		berkas, err := f.Unduh(ctx, b, func(n int) { lapor(fmt.Sprintf("Mengunduh %d%%", n)) })
		if err != nil {
			return err
		}
		fmt.Println(berkas)
	case "sebelum-ganti":
		return f.SebelumGanti(ctx, *paksa)
	case "siapkan":
		if err := f.Siapkan(ctx, lapor); err != nil {
			return err
		}
		tulisHasil("selesai", "")
	case "copot":
		return f.Copot(ctx, *hapusData)
	default:
		bantuan()
		return fmt.Errorf("perintah %q tidak dikenal", args[0])
	}
	return nil
}
