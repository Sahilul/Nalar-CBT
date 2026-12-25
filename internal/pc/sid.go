package pc

import (
	"crypto/sha1" //nolint:gosec // rumus SID layanan dari Windows
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// sidLayanan menghitung SID akun virtual NT SERVICE\<nama>, yang sudah berlaku
// walau layanannya belum didaftarkan.
func sidLayanan(nama string) string {
	b := make([]byte, 0, 2*len(nama))
	for _, u := range utf16.Encode([]rune(strings.ToUpper(nama))) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	h := sha1.Sum(b) //nolint:gosec // rumus SID layanan dari Windows
	sid := "S-1-5-80"
	for i := 0; i < len(h); i += 4 {
		sid += fmt.Sprintf("-%d", binary.LittleEndian.Uint32(h[i:]))
	}
	return sid
}
