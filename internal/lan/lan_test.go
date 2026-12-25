package lan

import (
	"net"
	"testing"
)

func ip(s string) net.IP { return net.ParseIP(s) }

func TestUrutkanMemilihJaringanSekolah(t *testing.T) {
	kasus := map[string]struct {
		kartu []kartu
		mau   string
	}{
		"kartu VirtualBox dan WSL tidak dipilih": {
			kartu: []kartu{
				{nama: "Ethernet 3", uraian: "VirtualBox Host-Only Ethernet Adapter", ip: ip("192.168.56.1"), kabel: true},
				{nama: "vEthernet (WSL)", uraian: "Hyper-V Virtual Ethernet Adapter", ip: ip("172.20.0.1"), kabel: true},
				{nama: "Wi-Fi", uraian: "Intel(R) Wi-Fi 6", ip: ip("192.168.1.23"), nirkabel: true, gerbang: true},
			},
			mau: "192.168.1.23",
		},
		"router tanpa internet tetap dipilih": {
			kartu: []kartu{
				{nama: "Loopback", ip: ip("127.0.0.1")},
				{nama: "Bluetooth", ip: ip("169.254.10.1")},
				{nama: "Ethernet", uraian: "Realtek PCIe GbE", ip: ip("10.10.0.2"), kabel: true},
			},
			mau: "10.10.0.2",
		},
		"hotspot dari komputer ini": {
			kartu: []kartu{
				{nama: "Local Area Connection* 10", uraian: "Microsoft Wi-Fi Direct Virtual Adapter #2", ip: ip("192.168.137.1"), nirkabel: true},
			},
			mau: "192.168.137.1",
		},
		"tanpa jaringan": {kartu: []kartu{{nama: "Loopback", ip: ip("127.0.0.1")}}, mau: ""},
	}
	for nama, k := range kasus {
		t.Run(nama, func(t *testing.T) {
			if got := pilih(urutkan(k.kartu), ""); got != k.mau {
				t.Fatalf("dapat %q, mau %q", got, k.mau)
			}
		})
	}
}

func TestPilihanDipakaiSelamaMasihAda(t *testing.T) {
	d := []Alamat{{IP: "192.168.1.5"}, {IP: "10.0.0.7"}}
	if got := pilih(d, "10.0.0.7"); got != "10.0.0.7" {
		t.Fatalf("pilihan diabaikan: %q", got)
	}
	if got := pilih(d, "10.0.0.99"); got != "192.168.1.5" {
		t.Fatalf("alamat yang sudah hilang masih dipakai: %q", got)
	}
}
