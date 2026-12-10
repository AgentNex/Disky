//go:build !unix

package fsinfo

import "io/fs"

// DeviceOf is unavailable here; Disky then treats every filesystem as one.
func DeviceOf(fs.FileInfo) (uint64, bool) { return 0, false }
