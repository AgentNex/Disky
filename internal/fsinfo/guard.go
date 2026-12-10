package fsinfo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Guard rejects deletion targets that are invalid, outside the scanned roots,
// or protected system/runtime locations. All comparisons happen on canonical
// paths so a symlinked directory cannot be used to escape a root.
type Guard struct {
	// Roots are the scanned storage roots. A deletion must stay strictly
	// inside one of them (the root itself is never deletable).
	Roots []string
	// Protected paths are protected recursively (the Termux prefix and the
	// running executable's directory).
	Protected []string
	// ProtectedExact paths are protected individually.
	ProtectedExact []string
	// AllowProtected disables the recursive protection check. It is only ever
	// enabled by an explicit opt-in flag.
	AllowProtected bool
}

var (
	// ErrInvalidPath marks empty, relative or malformed targets.
	ErrInvalidPath = errors.New("invalid path")
	// ErrOutsideRoots marks a target that escapes every scanned root.
	ErrOutsideRoots = errors.New("path is outside the scanned storage roots")
	// ErrIsRoot marks an attempt to delete a scan root itself.
	ErrIsRoot = errors.New("path is a storage root and cannot be deleted")
	// ErrProtected marks an essential system or runtime path.
	ErrProtected = errors.New("path is protected")
	// ErrAncestorOfRoot marks a target that contains a storage root.
	ErrAncestorOfRoot = errors.New("path contains a scanned storage root")
)

// NewGuard builds a guard, resolving every configured path.
func NewGuard(roots, protected, protectedExact []string, allowProtected bool) *Guard {
	g := &Guard{AllowProtected: allowProtected}
	for _, r := range roots {
		if resolved, err := Resolve(r); err == nil {
			g.Roots = append(g.Roots, resolved)
		}
	}
	for _, p := range protected {
		if resolved, err := Resolve(p); err == nil {
			g.Protected = append(g.Protected, resolved)
		}
	}
	for _, p := range protectedExact {
		if resolved, err := Resolve(p); err == nil {
			g.ProtectedExact = append(g.ProtectedExact, resolved)
		}
	}
	return g
}

// CanonicalTarget returns the canonical path used for validation without
// following a final symlink. This is the path that must be removed: deleting a
// symlink removes the link, never its target.
func CanonicalTarget(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%w: contains NUL", ErrInvalidPath)
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: %q is relative", ErrInvalidPath, path)
	}
	clean := filepath.Clean(path)
	if clean == string(filepath.Separator) {
		return "", fmt.Errorf("%w: refusing the filesystem root", ErrInvalidPath)
	}
	parent, err := Resolve(filepath.Dir(clean))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}
	return filepath.Join(parent, filepath.Base(clean)), nil
}

// ValidateDelete checks a single path and returns a descriptive error when the
// path must not be deleted.
func (g *Guard) ValidateDelete(path string) error {
	target, err := CanonicalTarget(path)
	if err != nil {
		return err
	}
	if isFilesystemRoot(target) {
		return fmt.Errorf("%w: %s", ErrInvalidPath, target)
	}
	if len(g.Roots) == 0 {
		return fmt.Errorf("%w: no storage roots configured", ErrOutsideRoots)
	}

	insideRoot := false
	for _, root := range g.Roots {
		if target == root {
			return fmt.Errorf("%w: %s", ErrIsRoot, target)
		}
		if IsWithin(root, target) {
			insideRoot = true
			continue
		}
		// Deleting an ancestor of a root would take the root with it.
		if IsWithin(target, root) {
			return fmt.Errorf("%w: %s contains %s", ErrAncestorOfRoot, target, root)
		}
	}
	if !insideRoot {
		return fmt.Errorf("%w: %s", ErrOutsideRoots, target)
	}

	if !g.AllowProtected {
		for _, p := range g.Protected {
			if IsWithin(p, target) {
				return fmt.Errorf("%w: %s is inside the protected runtime %s", ErrProtected, target, p)
			}
		}
	}
	for _, p := range g.ProtectedExact {
		if target == p {
			return fmt.Errorf("%w: %s is protected", ErrProtected, target)
		}
		// Never delete a directory that contains a protected file.
		if IsWithin(target, p) {
			return fmt.Errorf("%w: %s contains the protected path %s", ErrProtected, target, p)
		}
	}
	return nil
}

// ValidateAll validates a batch and returns a parallel slice of errors (nil for
// acceptable paths).
func (g *Guard) ValidateAll(paths []string) []error {
	out := make([]error, len(paths))
	for i, p := range paths {
		out[i] = g.ValidateDelete(p)
	}
	return out
}

// IsSafeToDelete is a convenience boolean wrapper.
func (g *Guard) IsSafeToDelete(path string) bool { return g.ValidateDelete(path) == nil }

func isFilesystemRoot(path string) bool {
	vol := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path, vol)
	rest = strings.Trim(rest, string(filepath.Separator))
	return rest == ""
}

// DangerousSystemPaths lists broad pseudo-filesystems and mount points that are
// never used as scan roots.
func DangerousSystemPaths() []string {
	return []string{
		"/proc", "/sys", "/dev", "/acct", "/apex", "/system", "/system_ext",
		"/vendor", "/odm", "/product", "/data/app", "/mnt",
	}
}

// IsDangerousSystemPath reports whether p is (or is inside) a pseudo-filesystem
// that Disky refuses to scan.
func IsDangerousSystemPath(p string) bool {
	clean := filepath.Clean(p)
	for _, bad := range DangerousSystemPaths() {
		if IsWithin(bad, clean) {
			return true
		}
	}
	return false
}

// ExecutablePath returns the resolved path of the running binary.
func ExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}
