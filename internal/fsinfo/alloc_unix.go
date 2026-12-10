//go:build unix

package fsinfo

import (
	"io/fs"
	"syscall"
)

// allocatedSize reports st_blocks*512 on Unix-like systems. Android's F2FS and
// ext4 report blocks, so Disky can show real disk usage rather than apparent
// size.
func allocatedSize(fi fs.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	// Directories report blocks too; they are small but real.
	alloc := int64(st.Blocks) * 512
	if alloc < 0 {
		return 0, false
	}
	return alloc, true
}
