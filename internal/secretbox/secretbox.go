// Package secretbox mengenkripsi data rahasia yang disimpan di database
// (misalnya kunci API penyedia Koreksi AI) dengan AES-256-GCM memakai kunci
// server APP_KEY.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
)

// Prefix menandai nilai terenkripsi. Angka versi memberi ruang untuk
// mengganti algoritme tanpa merusak data lama.
const Prefix = "enc:v1:"

// ErrNoKey berarti kunci server belum diisi.
var ErrNoKey = errors.New("kunci server belum ada; isi APP_KEY")

// ErrOpen berarti data tidak bisa dibuka: rusak, atau dienkripsi dengan
// kunci server lain (misalnya backup dari server lain).
var ErrOpen = errors.New("data rahasia tidak bisa dibuka dengan kunci server ini")

// Box mengenkripsi dan membuka data rahasia.
type Box struct {
	aead cipher.AEAD
}

// New membuat Box dari kunci 32 byte. Kunci kosong menghasilkan ErrNoKey.
func New(key []byte) (*Box, error) {
	if len(key) == 0 {
		return nil, ErrNoKey
	}
	if len(key) != 32 {
		return nil, errors.New("kunci server harus 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal mengenkripsi plain. label (misalnya nama setting) ikut diautentikasi,
// sehingga nilai terenkripsi tidak bisa dipindah ke setting lain.
func (b *Box) Seal(plain, label string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(plain), []byte(label))
	return Prefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// Open membuka nilai hasil Seal dengan label yang sama.
func (b *Box) Open(sealed, label string) (string, error) {
	if !IsSealed(sealed) {
		return "", ErrOpen
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(sealed, Prefix))
	n := b.aead.NonceSize()
	if err != nil || len(raw) < n+b.aead.Overhead() {
		return "", ErrOpen
	}
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], []byte(label))
	if err != nil {
		return "", ErrOpen
	}
	return string(plain), nil
}

// IsSealed melaporkan apakah v berbentuk nilai terenkripsi.
func IsSealed(v string) bool {
	return strings.HasPrefix(v, Prefix)
}
