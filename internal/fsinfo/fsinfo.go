// Package fsinfo provides filesystem metadata and path safety helpers.
package fsinfo

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Kind classifies a directory entry without requiring a second stat call in
// most cases.
type Kind uint8

const (
	KindOther Kind = iota
	KindFile
	KindDir
	KindSymlink
)

func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDir:
		return "dir"
	case KindSymlink:
		return "link"
	default:
		return "other"
	}
}

// Glyph returns a compact, single-width type indicator. The default set stays
// inside the basic Unicode blocks that most terminal fonts cover.
func (k Kind) Glyph() string {
	switch k {
	case KindDir:
		return "▸"
	case KindSymlink:
		return "↗"
	default:
		return "·"
	}
}

// Info is the metadata Disky keeps for one filesystem entry.
type Info struct {
	Path       string
	Name       string
	Size       int64 // apparent (logical) size
	Alloc      int64 // allocated size in bytes, 0 when unknown
	AllocKnown bool
	ModTime    time.Time
	Mode       fs.FileMode
	Kind       Kind
	LinkTarget string
}

// ErrNotExist reports a path that vanished; callers treat it as a skip rather
// than a failure.
var ErrNotExist = errors.New("path does not exist")

// Lstat reads metadata for path without following a final symlink.
func Lstat(path string) (Info, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Info{}, ErrNotExist
		}
		return Info{}, err
	}
	return fromFileInfo(path, fi), nil
}

// Stat follows symlinks and reads metadata for the target.
func Stat(path string) (Info, error) {
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Info{}, ErrNotExist
		}
		return Info{}, err
	}
	return fromFileInfo(path, fi), nil
}

// FromFileInfo builds Info from an already-fetched FileInfo, avoiding a second
// stat syscall during traversal.
func FromFileInfo(path string, fi fs.FileInfo) Info { return fromFileInfo(path, fi) }

func fromFileInfo(path string, fi fs.FileInfo) Info {
	info := Info{
		Path:    path,
		Name:    filepath.Base(path),
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
		Mode:    fi.Mode(),
		Kind:    KindOf(fi.Mode()),
	}
	if alloc, ok := allocatedSize(fi); ok {
		info.Alloc = alloc
		info.AllocKnown = true
	}
	if info.Kind == KindSymlink {
		if target, err := os.Readlink(path); err == nil {
			info.LinkTarget = target
		}
	}
	return info
}

// KindOf maps a file mode to a Kind.
func KindOf(mode fs.FileMode) Kind {
	switch {
	case mode.IsDir():
		return KindDir
	case mode&fs.ModeSymlink != 0:
		return KindSymlink
	case mode.IsRegular():
		return KindFile
	default:
		return KindOther
	}
}

// DiskSize returns the size Disky attributes to an entry: allocated blocks when
// the platform reports them, otherwise the apparent size.
func (i Info) DiskSize() int64 {
	if i.AllocKnown && i.Alloc > 0 {
		return i.Alloc
	}
	return i.Size
}

// Resolve returns a canonical absolute path. It resolves symlinks for the
// longest existing prefix and re-joins the remainder, so it also works for
// paths that do not exist yet (important before deletion validation).
func Resolve(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("empty path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)

	// Walk up to the longest prefix that exists, resolve it, then re-attach the
	// unresolved tail. This avoids EvalSymlinks failing on a missing leaf.
	rest := ""
	cur := abs
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return resolved, nil
			}
			return filepath.Clean(filepath.Join(resolved, rest)), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// IsWithin reports whether path is root itself or lives beneath it. Both paths
// should be cleaned or, preferably, produced by Resolve.
func IsWithin(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if root == path {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// SamePath compares two paths after cleaning and resolving.
func SamePath(a, b string) bool {
	ra, errA := Resolve(a)
	rb, errB := Resolve(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// Exists reports whether path exists (any type, symlinks not followed).
func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// IsDir reports whether path is a directory, following symlinks.
func IsDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Readable exercises the directory open path to check the process can read it.
func Readable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	_, readErr := f.Readdirnames(1)
	_ = f.Close()
	// An empty directory returns io.EOF, which still means it is readable.
	return readErr == nil || errors.Is(readErr, io.EOF)
}
