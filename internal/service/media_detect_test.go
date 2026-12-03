package service

import (
	"errors"
	"testing"
)

func TestDetectMedia(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	cases := []struct {
		name string
		head []byte
		want string
	}{
		{"a.png", png, "image/png"},
		// Nama .svg tidak menentukan tipe; isinya PNG.
		{"a.svg", png, "image/png"},
		{"lagu.mp3", []byte("ID3\x03\x00\x00\x00\x00\x00\x00"), "audio/mpeg"},
		{"lagu.mp3", []byte{0xFF, 0xFB, 0x90, 0x00}, "audio/mpeg"},
		{"b.wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), "audio/wav"},
	}
	for _, c := range cases {
		got, err := DetectMedia(c.head, c.name)
		if err != nil || got != c.want {
			t.Errorf("DetectMedia(%s) = %q, %v; mau %q", c.name, got, err, c.want)
		}
	}
	bad := []struct {
		name string
		head []byte
	}{
		{"evil.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
		{"evil.png", []byte(`<html><script>alert(1)</script></html>`)},
		{"evil.svg", []byte(`<?xml version="1.0"?><svg onload="alert(1)"/>`)},
		{"catatan.txt", []byte("halo")},
		{"x.mp3", []byte("bukan audio")},
	}
	for _, b := range bad {
		if got, err := DetectMedia(b.head, b.name); !errors.Is(err, ErrMediaType) {
			t.Errorf("DetectMedia(%s) = %q, %v; mau ditolak", b.name, got, err)
		}
	}
	if InlineMediaMime("image/svg+xml") || InlineMediaMime("text/html") || !InlineMediaMime("audio/mpeg") {
		t.Error("InlineMediaMime salah")
	}
}
