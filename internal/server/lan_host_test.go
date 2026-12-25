package server

import "testing"

func TestLanHost(t *testing.T) {
	const pc = "192.168.1.5"
	kasus := []struct{ dibuka, alamat, mau string }{
		{"localhost", pc, pc},
		{"localhost:8080", pc, pc + ":8080"},
		{"127.0.0.1:8080", pc, pc + ":8080"},
		{"[::1]:8080", pc, pc + ":8080"},
		{"PC-LAB:8080", pc, pc + ":8080"},
		{"10.0.0.7:8080", pc, "10.0.0.7:8080"},
		{"localhost:8080", "", "localhost:8080"},
	}
	for _, k := range kasus {
		if got := lanHost(k.dibuka, k.alamat); got != k.mau {
			t.Errorf("lanHost(%q, %q) = %q, mau %q", k.dibuka, k.alamat, got, k.mau)
		}
	}
}
