//go:build rusak

package main

import (
	"fmt"
	"os"
)

// Hanya untuk uji installer: versi yang layanannya langsung berhenti, supaya
// jalan kembali ke versi lama ikut diuji.
func init() {
	if len(os.Args) > 1 && os.Args[1] == "layanan" {
		fmt.Fprintln(os.Stderr, "sengaja rusak")
		os.Exit(1)
	}
}
