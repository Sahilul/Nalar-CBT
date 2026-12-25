package lan

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ifEthernet = 6
	ifWiFi     = 71
	statusUp   = 1
)

func kartuMenyala() []kartu {
	const bendera = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST |
		windows.GAA_FLAG_SKIP_DNS_SERVER | windows.GAA_FLAG_INCLUDE_GATEWAYS
	var isi []byte
	ukuran := uint32(16 << 10)
	for range 5 {
		isi = make([]byte, ukuran)
		p := (*windows.IpAdapterAddresses)(unsafe.Pointer(&isi[0])) //nolint:gosec // struktur Win32
		err := windows.GetAdaptersAddresses(windows.AF_INET, bendera, 0, p, &ukuran)
		if err == nil {
			return baca(p)
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return nil
		}
	}
	return nil
}

func baca(p *windows.IpAdapterAddresses) []kartu {
	var out []kartu
	for ; p != nil; p = p.Next {
		if p.OperStatus != statusUp {
			continue
		}
		for u := p.FirstUnicastAddress; u != nil; u = u.Next {
			out = append(out, kartu{
				nama:     windows.UTF16PtrToString(p.FriendlyName),
				uraian:   windows.UTF16PtrToString(p.Description),
				ip:       u.Address.IP(),
				gerbang:  p.FirstGatewayAddress != nil,
				kabel:    p.IfType == ifEthernet,
				nirkabel: p.IfType == ifWiFi,
			})
		}
	}
	return out
}
