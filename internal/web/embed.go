// Package web berisi template templ dan aset statis yang di-embed.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"sync"
)

var (
	assetVerMu sync.Mutex
	assetVer   = map[string]string{}

	// devDir: jika terisi (mode development), aset dibaca dari disk, bukan dari
	// binary, sehingga edit JS/CSS tidak perlu build ulang atau restart server.
	devDir string
)

// UseDiskStatic mengaktifkan pembacaan aset dari direktori dir bila ada.
// Mengembalikan true jika direktori ditemukan. Panggil sekali saat startup.
func UseDiskStatic(dir string) bool {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return false
	}
	devDir = dir
	return true
}

// DiskStatic melaporkan apakah aset dibaca dari disk.
func DiskStatic() bool { return devDir != "" }

// Asset mengembalikan URL aset statis dengan query versi (hash isi berkas),
// sehingga cache browser otomatis diperbarui saat berkas berubah.
func Asset(name string) string {
	assetVerMu.Lock()
	defer assetVerMu.Unlock()
	v, ok := assetVer[name]
	if !ok || devDir != "" {
		b, err := fs.ReadFile(StaticFS(), name)
		if err == nil {
			sum := sha256.Sum256(b)
			v = hex.EncodeToString(sum[:4])
		}
		assetVer[name] = v
	}
	if v == "" {
		return "/static/" + name
	}
	return "/static/" + name + "?v=" + v
}

//go:embed static
var staticFS embed.FS

// StaticFS mengembalikan filesystem aset statis (app.css, dsb).
func StaticFS() fs.FS {
	if devDir != "" {
		return os.DirFS(devDir)
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
