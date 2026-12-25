// Package pc menjalankan Nalar CBT di satu PC sekolah: PostgreSQL, Redis,
// server, dan worker diawasi oleh satu program.
package pc

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// proses adalah satu program pendamping yang berjalan di latar.
type proses struct {
	cmd     *exec.Cmd
	selesai chan struct{}
	err     error
}

// jalankanProses menyalakan program dan mencatat keluarannya ke berkas log.
func jalankanProses(exe, folder, log string, env []string, args ...string) (*proses, error) {
	out, err := bukaLog(log)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...) //nolint:gosec // program bawaan pemasangan
	cmd.Dir = folder
	cmd.Env = append(os.Environ(), env...)
	// Lewat pipa: Cygwin tidak bisa menulis ke berkas yang dibuka khusus
	// menambah, jadi log Redis akan kosong.
	pipa := struct{ io.Writer }{out}
	cmd.Stdout, cmd.Stderr = pipa, pipa
	cmd.WaitDelay = 5 * time.Second
	aturProses(cmd)
	if err := cmd.Start(); err != nil {
		_ = out.Close()
		return nil, fmt.Errorf("jalankan %s: %w", filepath.Base(exe), err)
	}
	ikatProses(cmd)
	p := &proses{cmd: cmd, selesai: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		_ = out.Close()
		close(p.selesai)
	}()
	return p, nil
}

func (p *proses) hidup() bool {
	select {
	case <-p.selesai:
		return false
	default:
		return true
	}
}

// tungguMati menunggu proses berakhir sendiri, lalu mematikannya paksa bila
// melewati batas.
func (p *proses) tungguMati(batas time.Duration) {
	select {
	case <-p.selesai:
		return
	case <-time.After(batas):
	}
	_ = p.cmd.Process.Kill()
	select {
	case <-p.selesai:
	case <-time.After(10 * time.Second):
	}
}

const batasLog = 10 << 20

// bukaLog membuka berkas log untuk ditambah. Berkas yang sudah besar disimpan
// sekali sebagai .lama.
func bukaLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > batasLog {
		_ = os.Remove(path + ".lama")
		_ = os.Rename(path, path+".lama")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640) //nolint:gosec // path dari pemasangan
}

// ekorLog membaca bagian akhir log untuk pesan galat.
func ekorLog(path string, n int64) string {
	f, err := os.Open(path) //nolint:gosec // path dari pemasangan
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err == nil && fi.Size() > n {
		_, _ = f.Seek(-n, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return string(b)
}

// portBebas melaporkan apakah port belum dipakai program lain.
func portBebas(host string, port int) bool {
	l, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// cariPort mengembalikan port bebas pertama dari daftar, lalu port acak.
func cariPort(host string, calon ...int) (int, error) {
	for _, p := range calon {
		if p > 0 && portBebas(host, p) {
			return p, nil
		}
	}
	l, err := net.Listen("tcp4", host+":0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	a, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("port acak tidak didapat")
	}
	return a.Port, nil
}
