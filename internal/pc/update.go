package pc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	alamatRilis = "https://api.github.com/repos/Sahilul/Nalar-CBT/releases?per_page=30"
	awalanTag   = "pc-"
	// NamaInstaller adalah nama berkas installer di setiap rilis PC.
	NamaInstaller = "Nalar-CBT-Setup.exe"
)

type rilis struct {
	Tag      string        `json:"tag_name"`
	Draft    bool          `json:"draft"`
	Uji      bool          `json:"prerelease"`
	Dibuat   time.Time     `json:"created_at"`
	Catatan  string        `json:"body"`
	Lampiran []berkasRilis `json:"assets"`
}

type berkasRilis struct {
	Nama   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Sidik  string `json:"digest"`
	Ukuran int64  `json:"size"`
}

// Baru adalah versi yang bisa dipasang.
type Baru struct {
	Ada     bool   `json:"ada"`
	Versi   string `json:"versi,omitempty"`
	Catatan string `json:"catatan,omitempty"`
	berkas  berkasRilis
}

func ambil(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "nalar-pc")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tidak bisa menghubungi GitHub, periksa internet PC ini: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("GitHub menjawab %s", res.Status)
	}
	return res, nil
}

// CekUpdate mencari rilis stabil yang lebih baru dari program ini. waktu adalah
// waktu commit program (detik Unix), diisi saat build.
func CekUpdate(ctx context.Context, versi, waktu string) (Baru, error) {
	res, err := ambil(ctx, alamatRilis)
	if err != nil {
		return Baru{}, err
	}
	defer func() { _ = res.Body.Close() }()
	var semua []rilis
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&semua); err != nil {
		return Baru{}, fmt.Errorf("jawaban GitHub tidak terbaca: %w", err)
	}
	detik, _ := strconv.ParseInt(waktu, 10, 64)
	return pilihRilis(semua, versi, time.Unix(detik, 0)), nil
}

// pilihRilis memakai created_at, yaitu waktu commit yang dirilis. Waktu
// penerbitan tidak dipakai supaya versi lama yang diterbitkan ulang tidak
// dianggap baru.
func pilihRilis(semua []rilis, versi string, waktu time.Time) Baru {
	var hasil Baru
	batas := waktu
	for _, r := range semua {
		v, ok := strings.CutPrefix(r.Tag, awalanTag)
		if !ok || r.Draft || r.Uji || v == versi || !r.Dibuat.After(batas) {
			continue
		}
		for _, a := range r.Lampiran {
			if a.Nama == NamaInstaller && strings.HasPrefix(a.Sidik, "sha256:") {
				hasil = Baru{Ada: true, Versi: v, Catatan: r.Catatan, berkas: a}
				batas = r.Dibuat
			}
		}
	}
	return hasil
}

// Unduh mengambil installer versi baru dan memeriksa sidiknya. Folder unduhan
// hanya bisa ditulisi admin.
func (f Folder) Unduh(ctx context.Context, b Baru, maju func(persen int)) (string, error) {
	if !b.Ada {
		return "", errors.New("tidak ada versi baru")
	}
	if err := os.RemoveAll(f.unduhan()); err != nil {
		return "", err
	}
	if err := os.MkdirAll(f.unduhan(), 0o750); err != nil {
		return "", err
	}
	res, err := ambil(ctx, b.berkas.URL)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	tujuan := filepath.Join(f.unduhan(), NamaInstaller)
	out, err := os.OpenFile(tujuan+".sebagian", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	hitung := &penghitung{total: b.berkas.Ukuran, maju: maju}
	_, err = io.Copy(io.MultiWriter(out, h, hitung), res.Body)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", fmt.Errorf("unduhan terputus: %w", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); "sha256:"+got != b.berkas.Sidik {
		_ = os.Remove(tujuan + ".sebagian")
		return "", errors.New("berkas unduhan tidak sama dengan yang diterbitkan, jadi tidak dipasang")
	}
	return tujuan, os.Rename(tujuan+".sebagian", tujuan)
}

type penghitung struct {
	n, total int64
	akhir    int
	maju     func(int)
}

func (p *penghitung) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if p.total > 0 && p.maju != nil {
		if x := int(p.n * 100 / p.total); x != p.akhir {
			p.akhir = x
			p.maju(x)
		}
	}
	return len(b), nil
}
