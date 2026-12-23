package web

import (
	"strconv"
	"time"
)

// AppVersion ditampilkan di dashboard; dapat ditimpa saat build (-ldflags -X).
var AppVersion = "0.1.0-dev"

// serverClock mengembalikan jam server (HH.MM.SS).
func serverClock() string { return time.Now().Format("15.04.05") }

// serverClockISO mengembalikan jam dinding server tanpa zona, agar browser
// menampilkan jam server apa adanya.
func serverClockISO() string { return time.Now().Format("2006-01-02T15:04:05") }

// navItems mengembalikan item grup yang boleh dibuka pengguna.
func navItems(g NavGroup, can CanFunc) []NavItem {
	out := make([]NavItem, 0, len(g.Items))
	for _, it := range g.Items {
		if it.Perm == "" || can(it.Perm) {
			out = append(out, it)
		}
	}
	return out
}

// crumb adalah keterangan letak halaman di bilah atas: nama grup untuk halaman
// menu, tautan ke halaman menunya untuk halaman turunan (mis. Soal di Banksoal).
func crumb(title string, groups []NavGroup) (label, href string) {
	for _, g := range groups {
		for _, it := range g.Items {
			if it.Active && it.Label == title {
				return g.Label, ""
			}
			if it.Active {
				return it.Label, it.Href
			}
		}
	}
	return title, ""
}

var (
	hariID  = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	bulanID = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
)

// tanggalID memformat tanggal dalam bahasa Indonesia, mis. "Jumat, 20 November 2026".
func tanggalID(t time.Time) string {
	return hariID[t.Weekday()] + ", " + strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// HariID mengembalikan nama hari bahasa Indonesia, mis. "Senin".
func HariID(t time.Time) string { return hariID[t.Weekday()] }

// WaktuRingkas menulis tanggal dan jam pendek, mis. "23 Des, 08.37"; tahun
// ditulis bila bukan tahun berjalan.
func WaktuRingkas(t time.Time) string {
	t = t.Local()
	d := strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1][:3]
	if t.Month() == time.August {
		d = strconv.Itoa(t.Day()) + " Agu"
	}
	if t.Year() != time.Now().Year() {
		d += " " + strconv.Itoa(t.Year())
	}
	return d + ", " + t.Format("15.04")
}

// TanggalPanjangID memformat tanggal tanpa nama hari, mis. "21 Desember 2026".
func TanggalPanjangID(t time.Time) string {
	return strconv.Itoa(t.Day()) + " " + bulanID[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// TanggalID memformat tanggal dengan nama hari, mis. "Senin, 21 Desember 2026".
func TanggalID(t time.Time) string { return tanggalID(t) }

func yearNow() string { return strconv.Itoa(time.Now().Year()) }
