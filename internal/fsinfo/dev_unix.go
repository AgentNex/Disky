//go:build unix

package fsinfo

import (
	"io/fs"
	"syscall"
)

// DeviceOf reports the filesystem device id, used to detect mount boundaries.
func DeviceOf(fi fs.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Dev), true
}
