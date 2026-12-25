//go:build !windows

package pc

import (
	"context"
	"os"
)

const (
	layananDB    = "NalarDB"
	layananNalar = "NalarCBT"
)

func (f Folder) siapkanFolder(context.Context) error {
	for _, d := range []string{f.redis(), f.media(), f.cadangan(), f.log(), f.db(), f.db() + "-sandi"} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (f Folder) kunciFolderDB(context.Context) error { return nil }
func izinkanSalinan(context.Context, string) error   { return nil }
func (f Folder) pasangLayanan(context.Context) error { return errHanyaWindows }
func (f Folder) copotLayanan(context.Context) error  { return errHanyaWindows }
func keadaanLayanan(string) string                   { return KeadaanTanya }
func mulaiLayanan(context.Context, string) error     { return errHanyaWindows }
func hentikanLayanan(context.Context, string) error  { return errHanyaWindows }
func nyalakanDB() error                              { return errHanyaWindows }
func cegahTidur(context.Context)                     {}
func memoriMB() int                                  { return 4096 }
func sisaDiskMB(string) uint64                       { return 0 }

// Layanan hanya ada di Windows.
func Layanan(Folder, string) error { return errHanyaWindows }

// DariWindows selalu false di luar Windows.
func DariWindows() bool { return false }
