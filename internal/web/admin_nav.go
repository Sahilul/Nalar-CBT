package web

import (
	"strconv"
	"strings"
	"time"
)

// AppVersion ditampilkan di dashboard; dapat ditimpa saat build (-ldflags -X).
var AppVersion = "0.1.0-dev"

// serverClock mengembalikan jam server (HH:MM:SS).
func serverClock() string { return time.Now().Format("15:04:05") }

// serverClockISO mengembalikan jam dinding server tanpa zona, agar browser
// menampilkan jam server apa adanya.
func serverClockISO() string { return time.Now().Format("2006-01-02T15:04:05") }

// firstHref mengembalikan tautan item pertama yang diizinkan dalam grup.
func firstHref(g NavGroup, can CanFunc) string {
	for _, it := range g.Items {
		if it.Perm == "" || can(it.Perm) {
			return it.Href
		}
	}
	return ""
}

// activeGroup mengembalikan grup yang sedang aktif, atau nil.
func activeGroup(groups []NavGroup) *NavGroup {
	for i := range groups {
		if groups[i].Active {
			return &groups[i]
		}
	}
	return nil
}

// groupStyle adalah kelas warna satu grup menu (palet Desain UI).
type groupStyle struct {
	Nav   string // teks tautan navbar
	NavOn string // latar tautan navbar saat grup aktif
	Icon  string // kotak ikon di kartu akses cepat
	Pill  string // pill item di kartu akses cepat
	Step  string // bulatan nomor langkah panduan
	SubOn string // item submenu aktif (isi penuh, teks putih)
}

// groupTone mengembalikan kelas warna per warna grup.
func groupTone(color string) groupStyle {
	switch color {
	case "red":
		return groupStyle{"text-red-700", "bg-red-50", "bg-red-100 text-red-700", "bg-red-50 text-red-800 hover:bg-red-100", "bg-red-100 text-red-700", "bg-red-600 text-white shadow-sm"}
	case "green":
		return groupStyle{"text-green-700", "bg-green-50", "bg-green-100 text-green-700", "bg-green-50 text-green-800 hover:bg-green-100", "bg-green-100 text-green-700", "bg-green-700 text-white shadow-sm"}
	case "indigo":
		return groupStyle{"text-indigo-700", "bg-indigo-50", "bg-indigo-100 text-indigo-700", "bg-indigo-50 text-indigo-800 hover:bg-indigo-100", "bg-indigo-100 text-indigo-700", "bg-indigo-600 text-white shadow-sm"}
	case "amber":
		return groupStyle{"text-amber-700", "bg-amber-50", "bg-amber-100 text-amber-700", "bg-amber-50 text-amber-800 hover:bg-amber-100", "bg-amber-100 text-amber-700", "bg-amber-700 text-white shadow-sm"}
	default:
		return groupStyle{"text-blue-800", "bg-blue-50", "bg-blue-100 text-blue-700", "bg-blue-50 text-blue-800 hover:bg-blue-100", "bg-blue-100 text-blue-700", "bg-brand-600 text-white shadow-sm"}
	}
}

// stepColors adalah urutan warna bulatan langkah panduan dashboard.
var stepColors = []string{"blue", "red", "green", "indigo", "amber"}

func stepTone(i int) string { return groupTone(stepColors[i%len(stepColors)]).Step }

// initial mengembalikan huruf pertama (kapital) untuk avatar/logo.
func initial(s string) string {
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return "?"
}

var (
	hariID  = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	bulanID = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
)

// tanggalID memformat tanggal dalam bahasa Indonesia, mis. "Jumat, 20 November 2026".
func tanggalID(t time.Time) string {
	return hariID[t.Weekday()] + ", " + strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func serverDate() string { return tanggalID(time.Now()) }

// HariID mengembalikan nama hari bahasa Indonesia, mis. "Senin".
func HariID(t time.Time) string { return hariID[t.Weekday()] }

// TanggalPanjangID memformat tanggal tanpa nama hari, mis. "21 Desember 2026".
func TanggalPanjangID(t time.Time) string {
	return strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// TanggalID memformat tanggal dengan nama hari, mis. "Senin, 21 Desember 2026".
func TanggalID(t time.Time) string { return tanggalID(t) }

func instName(s SessionView) string {
	if s.InstName != "" {
		return s.InstName
	}
	return "Nalar CBT"
}

func instCity(s SessionView) string {
	if s.InstCity != "" {
		return s.InstCity
	}
	return "Computer Based Test"
}

func yearNow() string { return strconv.Itoa(time.Now().Year()) }
