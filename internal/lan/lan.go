// Package lan mencari alamat komputer ini di jaringan lokal, yaitu alamat yang
// dibuka siswa dari HP atau laptop di WiFi yang sama.
package lan

import (
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// Alamat adalah satu alamat IPv4 komputer ini.
type Alamat struct {
	IP   string `json:"ip"`
	Nama string `json:"nama"`
	// Virtual menandai kartu jaringan buatan program lain (VirtualBox, VPN).
	Virtual bool `json:"virtual,omitempty"`
}

// kartu adalah satu kartu jaringan yang menyala.
type kartu struct {
	nama     string
	uraian   string
	ip       net.IP
	gerbang  bool
	kabel    bool
	nirkabel bool
}

var kataVirtual = []string{
	"virtualbox", "vmware", "hyper-v", "vethernet", "wsl", "docker", "tap-", "wireguard",
	"tailscale", "zerotier", "hamachi", "radmin", "vpn", "wintun", "bridge", "utun", "loopback",
}

func (k kartu) virtual() bool {
	s := strings.ToLower(k.nama + " " + k.uraian)
	for _, v := range kataVirtual {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}

func (k kartu) nilai() int {
	n := 0
	if k.gerbang {
		n += 40
	}
	if k.kabel {
		n += 6
	}
	if k.nirkabel {
		n += 5
	}
	if k.ip.IsPrivate() {
		n += 20
	}
	// Alamat bawaan hotspot Windows: siswa tersambung ke komputer ini sendiri.
	if k.ip.String() == "192.168.137.1" {
		n += 10
	}
	if k.virtual() {
		n -= 100
	}
	return n
}

func urutkan(ks []kartu) []Alamat {
	pakai := ks[:0:0]
	for _, k := range ks {
		if k.ip = k.ip.To4(); k.ip == nil || k.ip.IsLoopback() || k.ip.IsLinkLocalUnicast() || k.ip.IsUnspecified() {
			continue
		}
		pakai = append(pakai, k)
	}
	sort.SliceStable(pakai, func(i, j int) bool { return pakai[i].nilai() > pakai[j].nilai() })
	out := make([]Alamat, 0, len(pakai))
	for _, k := range pakai {
		out = append(out, Alamat{IP: k.ip.String(), Nama: k.nama, Virtual: k.virtual()})
	}
	return out
}

// Daftar mengembalikan semua alamat, yang paling mungkin dipakai siswa lebih
// dulu.
func Daftar() []Alamat { return urutkan(kartuMenyala()) }

var (
	mu      sync.Mutex
	simpan  []Alamat
	kapan   time.Time
	umurIsi = 10 * time.Second
)

// Pilih mengembalikan alamat untuk siswa. pilihan dipakai bila masih dimiliki
// komputer ini; selain itu alamat terbaik. Kosong bila tidak ada jaringan.
func Pilih(pilihan string) string {
	mu.Lock()
	if time.Since(kapan) > umurIsi {
		simpan, kapan = Daftar(), time.Now()
	}
	daftar := simpan
	mu.Unlock()
	return pilih(daftar, pilihan)
}

func pilih(daftar []Alamat, pilihan string) string {
	for _, a := range daftar {
		if a.IP == pilihan {
			return a.IP
		}
	}
	if len(daftar) == 0 {
		return ""
	}
	return daftar[0].IP
}
