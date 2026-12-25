//go:build !windows

package pc

import "os/exec"

const namaExe = ""

func aturProses(*exec.Cmd) {}

func ikatProses(*exec.Cmd) {}
