package secretbox

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestSealOpen(t *testing.T) {
	b, err := New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s1, err := b.Seal("sk-rahasia", "ai.api_key")
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := b.Seal("sk-rahasia", "ai.api_key")
	if !IsSealed(s1) || strings.Contains(s1, "rahasia") || s1 == s2 {
		t.Fatalf("hasil seal = %q / %q (harus berawalan %q, tidak memuat teks asli, dan berbeda tiap kali)", s1, s2, Prefix)
	}
	got, err := b.Open(s1, "ai.api_key")
	if err != nil || got != "sk-rahasia" {
		t.Fatalf("open = %q err=%v", got, err)
	}
	// Label lain, kunci lain, data rusak: semuanya ditolak.
	if _, err := b.Open(s1, "ai.lain"); !errors.Is(err, ErrOpen) {
		t.Errorf("label lain: err = %v", err)
	}
	other, _ := New(bytes.Repeat([]byte{8}, 32))
	if _, err := other.Open(s1, "ai.api_key"); !errors.Is(err, ErrOpen) {
		t.Errorf("kunci lain: err = %v", err)
	}
	for _, bad := range []string{"sk-rahasia", Prefix, Prefix + "!!!", s1[:len(s1)-4]} {
		if _, err := b.Open(bad, "ai.api_key"); !errors.Is(err, ErrOpen) {
			t.Errorf("Open(%q): err = %v", bad, err)
		}
	}
}

func TestNewKey(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, ErrNoKey) {
		t.Errorf("kunci kosong: err = %v", err)
	}
	if _, err := New([]byte("pendek")); err == nil {
		t.Error("kunci pendek harus ditolak")
	}
}
