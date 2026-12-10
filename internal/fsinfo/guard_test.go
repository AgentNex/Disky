package fsinfo

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAndIsWithin(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := Resolve(filepath.Join(nested, "missing", "leaf.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsWithin(resolved, filepath.Join(resolved)) {
		t.Fatal("path should be within itself")
	}
	if IsWithin(nested, dir) {
		t.Fatal("parent must not be considered within child")
	}
	if !IsWithin(dir, nested) {
		t.Fatal("child should be within parent")
	}
	// Sibling with a shared prefix must not be considered contained.
	sibling := dir + "-evil"
	if IsWithin(dir, sibling) {
		t.Fatalf("%q must not be within %q", sibling, dir)
	}
}

func TestResolveSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	resolved, err := Resolve(filepath.Join(root, "link", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if IsWithin(root, resolved) {
		t.Fatalf("symlink target %q resolved inside root", resolved)
	}
	// But deleting the link itself must stay inside the root.
	target, err := CanonicalTarget(filepath.Join(root, "link"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsWithin(root, target) {
		t.Fatalf("link leaf should resolve inside root, got %q", target)
	}
}

func TestGuardRejectsUnsafe(t *testing.T) {
	root := t.TempDir()
	prefix := filepath.Join(root, "usr")
	inside := filepath.Join(root, "cache", "item.bin")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "tool", "dsc")
	_ = os.MkdirAll(filepath.Dir(exe), 0o755)
	_ = os.WriteFile(exe, []byte("bin"), 0o755)

	g := NewGuard([]string{root}, []string{prefix}, []string{exe}, false)

	if err := g.ValidateDelete(inside); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	cases := []struct {
		path string
		want error
	}{
		{"", ErrInvalidPath},
		{"relative/path", ErrInvalidPath},
		{"/", ErrInvalidPath},
		{root, ErrIsRoot},
		{filepath.Dir(root), ErrAncestorOfRoot},
		{filepath.Join(prefix, "bin", "go"), ErrProtected},
		{prefix, ErrProtected},
		{exe, ErrProtected},
		{filepath.Dir(exe), ErrProtected},
		{filepath.Join(root, "..", "outside"), ErrOutsideRoots},
	}
	for _, tc := range cases {
		err := g.ValidateDelete(tc.path)
		if err == nil {
			t.Errorf("expected rejection for %q", tc.path)
			continue
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.path, err, tc.want)
		}
	}

	escaping := filepath.Join(root, "..", filepath.Base(t.TempDir()))
	if err := g.ValidateDelete(escaping); err == nil {
		t.Error("expected traversal outside root to be rejected")
	}

	// Traversal written with explicit dot-dot segments must be rejected too.
	if err := g.ValidateDelete(root + "/../../../etc/passwd"); err == nil {
		t.Error("expected dot-dot traversal to be rejected")
	}
}

func TestGuardAllowProtected(t *testing.T) {
	root := t.TempDir()
	prefix := filepath.Join(root, "usr")
	if err := os.MkdirAll(filepath.Join(prefix, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	g := NewGuard([]string{root}, []string{prefix}, nil, true)
	if err := g.ValidateDelete(prefix); err != nil {
		t.Fatalf("root itself: %v", err)
	}
	if err := g.ValidateDelete(filepath.Join(prefix, "lib")); err != nil {
		t.Fatalf("allow-protected should permit %v", err)
	}
}

func TestKindOfAndGlyph(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != KindFile || info.Size != 5 {
		t.Fatalf("unexpected %+v", info)
	}
	if info.DiskSize() <= 0 {
		t.Fatalf("expected a positive disk size, got %d", info.DiskSize())
	}
	dirInfo, err := Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Kind != KindDir || dirInfo.Kind.Glyph() == "" {
		t.Fatalf("unexpected %+v", dirInfo)
	}
	if _, err := Lstat(filepath.Join(dir, "nope")); !errors.Is(err, ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestDangerousSystemPaths(t *testing.T) {
	for _, p := range []string{"/proc/self", "/sys/class", "/dev/urandom", "/apex/com.android.runtime"} {
		if !IsDangerousSystemPath(p) {
			t.Errorf("%q should be marked dangerous", p)
		}
	}
	for _, p := range []string{"/data/data/com.termux/files/home", "/storage/emulated/0", "/srv/media"} {
		if IsDangerousSystemPath(p) {
			t.Errorf("%q should not be marked dangerous", p)
		}
	}
}
