//go:build !unix

package fsinfo

import "io/fs"

// allocatedSize is unavailable on this platform; Disky falls back to apparent
// size and labels it as such.
func allocatedSize(fs.FileInfo) (int64, bool) { return 0, false }
