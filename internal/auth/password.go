// Package auth berisi hash password, sesi, dan otorisasi.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/argon2"
)

// ErrInvalidHash menandakan format hash tidak dikenali.
var ErrInvalidHash = errors.New("format hash password tidak valid")

// ErrIncompatibleVersion menandakan versi argon2 tidak didukung.
var ErrIncompatibleVersion = errors.New("versi argon2 tidak didukung")

// Params adalah parameter argon2id.
type Params struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

// DefaultParams adalah parameter default (OWASP 2024: 19 MiB, t=2, p=1).
var DefaultParams = Params{
	Memory:      19 * 1024,
	Iterations:  2,
	Parallelism: 1,
	SaltLength:  16,
	KeyLength:   32,
}

// hashSlots membatasi hash yang dihitung bersamaan. Satu hash memakai 19 MiB,
// jadi ratusan login serentak tanpa batas menghabiskan memori server. Satu
// inti disisakan agar jawaban peserta lain tetap tersimpan cepat.
var hashSlots = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)-1))

// hashWaiting menghitung hash yang masih menunggu slot.
var hashWaiting atomic.Int64

// HashSlots adalah jumlah hash yang dihitung bersamaan.
func HashSlots() int { return cap(hashSlots) }

// HashWaiting adalah jumlah pemeriksaan password yang belum mendapat slot.
func HashWaiting() int { return int(hashWaiting.Load()) }

func idKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	hashWaiting.Add(1)
	hashSlots <- struct{}{}
	hashWaiting.Add(-1)
	defer func() { <-hashSlots }()
	return argon2.IDKey(password, salt, time, memory, threads, keyLen)
}

// HashPassword menghasilkan hash argon2id dalam format PHC.
func HashPassword(password string) (string, error) {
	return HashPasswordWithParams(password, DefaultParams)
}

// HashPasswordWithParams menghasilkan hash argon2id dengan parameter tertentu.
func HashPasswordWithParams(password string, p Params) (string, error) {
	salt := make([]byte, p.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("baca salt acak: %w", err)
	}

	key := idKey([]byte(password), salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLength)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Iterations, p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword membandingkan password dengan hash PHC argon2id.
func VerifyPassword(password, encoded string) (bool, error) {
	p, salt, key, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}

	other := idKey([]byte(password), salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLength)
	if subtle.ConstantTimeCompare(key, other) == 1 {
		return true, nil
	}
	return false, nil
}

func decodeHash(encoded string) (Params, []byte, []byte, error) {
	var p Params

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, nil, nil, ErrInvalidHash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	if version != argon2.Version {
		return p, nil, nil, ErrIncompatibleVersion
	}

	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Iterations, &p.Parallelism); err != nil {
		return p, nil, nil, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	if len(salt) > math.MaxUint32 {
		return p, nil, nil, ErrInvalidHash
	}
	p.SaltLength = uint32(len(salt)) //nolint:gosec // sudah dibatasi di atas

	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	if len(key) > math.MaxUint32 {
		return p, nil, nil, ErrInvalidHash
	}
	p.KeyLength = uint32(len(key)) //nolint:gosec // sudah dibatasi di atas

	return p, salt, key, nil
}
