package ai

import (
	"context"
	"errors"
	"fmt"
	"net"
)

// Kind menggolongkan kesalahan penilaian.
type Kind int

// Golongan kesalahan.
const (
	// KindTemporary: batas laju, server penyedia, waktu habis, jaringan.
	// Pekerjaan dicoba lagi nanti.
	KindTemporary Kind = iota + 1
	// KindPermanent: kunci ditolak, model tidak ada, permintaan ditolak.
	// Seluruh antrean berhenti sampai admin memperbaiki pengaturan.
	KindPermanent
	// KindBadOutput: keluaran model tidak sesuai bentuk. Dicoba sekali lagi,
	// lalu jawaban diserahkan ke guru.
	KindBadOutput
	// KindRefused: model menolak menilai. Jawaban diserahkan ke guru.
	KindRefused
)

// Error adalah kesalahan dari penyedia atau dari validasi keluaran.
type Error struct {
	Kind   Kind
	Status int
	Msg    string
}

func (e *Error) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("%s (%d)", e.Msg, e.Status)
	}
	return e.Msg
}

// KindOf mengembalikan golongan err. Kesalahan yang tidak dikenal (jaringan,
// waktu habis) dianggap sementara.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindTemporary
}

// kindOfStatus menggolongkan kode HTTP dari penyedia.
func kindOfStatus(status int) Kind {
	switch {
	case status == 408 || status == 409 || status == 425 || status == 429 || status >= 500:
		return KindTemporary
	default:
		return KindPermanent
	}
}

// statusMsg adalah pesan untuk admin per kode HTTP.
func statusMsg(status int, detail string) string {
	var msg string
	switch status {
	case 401:
		msg = "kunci API ditolak"
	case 403:
		msg = "kunci API tidak punya akses ke model ini"
	case 404:
		msg = "alamat API atau model tidak ditemukan"
	case 429:
		msg = "batas laju penyedia tercapai"
	case 400, 422:
		msg = "permintaan ditolak penyedia"
	default:
		if status >= 500 {
			msg = "server penyedia bermasalah"
		} else {
			msg = "penyedia mengembalikan kesalahan"
		}
	}
	if detail != "" {
		msg += ": " + cut(detail, 200)
	}
	return msg
}

// networkError membungkus kesalahan jaringan dan waktu habis.
func networkError(err error) error {
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return &Error{Kind: KindTemporary, Msg: "penyedia tidak menjawab sebelum batas waktu"}
	case errors.Is(err, context.Canceled):
		return err
	default:
		return &Error{Kind: KindTemporary, Msg: "tidak bisa menghubungi penyedia: " + cut(err.Error(), 200)}
	}
}
