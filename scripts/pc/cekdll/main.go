// Command cekdll memastikan setiap program dan DLL di folder installer hanya
// butuh DLL yang ikut dipasang atau yang selalu ada di Windows 10. Runner CI
// punya Visual C++ runtime, jadi DLL yang tertinggal tidak ketahuan dengan
// menjalankan programnya di sana.
package main

import (
	"debug/pe"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// bawaanWindows ada di semua Windows 10 64-bit.
var bawaanWindows = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`advapi32 bcrypt cfgmgr32 comctl32 comdlg32 crypt32 dbghelp dnsapi gdi32
		iphlpapi kernel32 mscoree mswsock msvcrt netapi32 normaliz ntdll ole32 oleaut32 powrprof psapi rpcrt4 secur32
		shell32 shlwapi ucrtbase user32 userenv version winhttp winmm wldap32 ws2_32 wtsapi32`) {
		bawaanWindows[n+".dll"] = true
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "pakai: cekdll <folder>")
		os.Exit(2)
	}
	folder := map[string]map[string]bool{}
	var berkas []string
	err := filepath.WalkDir(os.Args[1], func(p string, d fs.DirEntry, err error) error { //nolint:gosec // folder pilihan pemakai alat
		if err != nil || d.IsDir() {
			return err
		}
		n := strings.ToLower(d.Name())
		if ext := filepath.Ext(n); ext == ".dll" || ext == ".exe" {
			berkas = append(berkas, p)
			dir := filepath.Dir(p)
			if folder[dir] == nil {
				folder[dir] = map[string]bool{}
			}
			folder[dir][n] = true
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	kurang := map[string][]string{}
	for _, p := range berkas {
		f, err := pe.Open(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			os.Exit(2)
		}
		libs, err := impor(f)
		_ = f.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			os.Exit(2)
		}
		for _, l := range libs {
			l = strings.ToLower(l)
			if bawaanWindows[l] || strings.HasPrefix(l, "api-ms-win-") || strings.HasPrefix(l, "ext-ms-") {
				continue
			}
			// DLL di pgsql/lib dimuat postgres.exe, jadi dicari di pgsql/bin.
			dir := filepath.Dir(p)
			if folder[dir][l] || folder[filepath.Join(filepath.Dir(dir), "bin")][l] || l == "postgres.exe" {
				continue
			}
			kurang[l] = append(kurang[l], filepath.Base(p))
		}
	}
	if len(kurang) == 0 {
		fmt.Printf("%d program dan DLL diperiksa, tidak ada yang kurang\n", len(berkas))
		return
	}
	var nama []string
	for n := range kurang {
		nama = append(nama, n)
	}
	sort.Strings(nama)
	for _, n := range nama {
		fmt.Printf("%s dibutuhkan oleh %s\n", n, strings.Join(kurang[n], ", "))
	}
	os.Exit(1)
}

// impor membaca nama DLL dari simbol impor ("Fungsi:nama.dll").
func impor(f *pe.File) ([]string, error) {
	simbol, err := f.ImportedSymbols()
	if err != nil {
		return nil, err
	}
	ada := map[string]bool{}
	var out []string
	for _, s := range simbol {
		if i := strings.LastIndex(s, ":"); i >= 0 && !ada[s[i+1:]] {
			ada[s[i+1:]] = true
			out = append(out, s[i+1:])
		}
	}
	return out, nil
}
