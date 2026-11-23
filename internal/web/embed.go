// Package web berisi template templ dan aset statis yang di-embed.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"sync"
)

var (
	assetVerMu sync.Mutex
	assetVer   = map[string]string{}
)

// Asset mengembalikan URL aset statis dengan query versi (hash isi berkas),
// sehingga cache browser otomatis diperbarui saat berkas berubah.
func Asset(name string) string {
	assetVerMu.Lock()
	defer assetVerMu.Unlock()
	v, ok := assetVer[name]
	if !ok {
		b, err := fs.ReadFile(staticFS, "static/"+name)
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
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
