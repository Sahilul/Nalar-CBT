//go:build !windows

package lan

import "net"

func kartuMenyala() []kartu {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []kartu
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		as, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok {
				out = append(out, kartu{nama: i.Name, ip: n.IP})
			}
		}
	}
	return out
}
