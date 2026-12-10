package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fixture builds a small controlled tree and returns its root.
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustWrite := func(rel string, size int) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("alpha.bin", 4096)
	mustWrite("docs/readme.md", 100)
	mustWrite("docs/manual.pdf", 9000)
	mustWrite("media/photo.jpg", 20000)
	mustWrite("media/sub/clip.mp4", 5000)
	return root
}

func runScan(t *testing.T, opts Options) (*Scanner, Stats) {
	t.Helper()
	sc := New(opts)
	stats := sc.Run(context.Background())
	return sc, stats
}

func TestScannerAggregates(t *testing.T) {
	root := fixture(t)
	sc, stats := runScan(t, Options{Roots: []Root{{Path: root, Status: StatusIncluded}}, Concurrency: 3})

	if !stats.Complete {
		t.Fatalf("scan should be complete: %+v", stats)
	}
	if stats.Files != 5 {
		t.Fatalf("files = %d, want 5", stats.Files)
	}
	// root + docs + media + media/sub
	if stats.Dirs != 4 {
		t.Fatalf("dirs = %d, want 4", stats.Dirs)
	}
	if stats.Size <= 0 || stats.Apparent < 38000 {
		t.Fatalf("unexpected sizes: %+v", stats)
	}

	idx := sc.Index()
	roots := idx.RootIDs()
	if len(roots) != 1 {
		t.Fatalf("roots = %d", len(roots))
	}
	children := idx.Children(roots[0], SortSize, false)
	if len(children) != 3 {
		t.Fatalf("children = %d, want 3 (alpha.bin, docs, media)", len(children))
	}
	// Largest child must be media.
	if children[0].Name != "media" || children[0].Kind != KindDir {
		t.Fatalf("largest child = %q (%v)", children[0].Name, children[0].Kind)
	}
	media := children[0]
	if media.Apparent < 25000 {
		t.Fatalf("media apparent = %d, want >= 25000", media.Apparent)
	}
	if media.Files != 2 || media.Dirs != 1 {
		t.Fatalf("media files/dirs = %d/%d, want 2/1", media.Files, media.Dirs)
	}

	top := idx.TopFiles()
	if len(top) == 0 || top[0].Name != "photo.jpg" {
		t.Fatalf("top file = %+v, want photo.jpg", top)
	}
	if got := idx.Path(media.ID); got != filepath.Join(root, "media") {
		t.Fatalf("path = %q", got)
	}

	// Sorting by name must put directories first.
	byName := idx.Children(roots[0], SortName, false)
	if byName[0].Kind != KindDir {
		t.Fatalf("name sort should group dirs first, got %v", byName[0])
	}
	// Reversed size sort puts the smallest entry first.
	small := idx.Children(roots[0], SortSize, true)
	if small[len(small)-1].Name != "media" {
		t.Fatalf("reversed sort tail = %q", small[len(small)-1].Name)
	}
	if got := idx.SearchDirs("sub", 10); len(got) != 1 || got[0].Name != "sub" {
		t.Fatalf("search = %+v", got)
	}
}

func TestScannerDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.bin"), make([]byte, 4000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	// A loop must not be followed either.
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	sc, stats := runScan(t, Options{Roots: []Root{{Path: root, Status: StatusIncluded}}})
	if stats.Files != 0 {
		t.Fatalf("files = %d, symlink targets must not be traversed", stats.Files)
	}
	if stats.Symlinks != 2 {
		t.Fatalf("symlinks = %d, want 2", stats.Symlinks)
	}
	children := sc.Index().Children(sc.Index().RootIDs()[0], SortName, false)
	for _, c := range children {
		if c.Kind != KindSymlink {
			t.Fatalf("unexpected entry %+v", c)
		}
	}
}

func TestScannerUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: permission bits are not enforced")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)

	sc, stats := runScan(t, Options{Roots: []Root{{Path: root, Status: StatusIncluded}}})
	if !stats.Complete {
		t.Fatal("scan must finish even with unreadable directories")
	}
	if stats.Errors == 0 {
		t.Fatal("expected a recorded error")
	}
	if sc.Index().IssueCount() == 0 {
		t.Fatal("expected an issue")
	}
	// The unreadable directory must still be listed.
	children := sc.Index().Children(sc.Index().RootIDs()[0], SortName, false)
	found := false
	for _, c := range children {
		if c.Name == "locked" {
			found = true
			if !c.Has(FlagUnreadable) {
				t.Fatal("unreadable flag missing")
			}
		}
	}
	if !found {
		t.Fatal("unreadable directory missing from index")
	}
}

func TestScannerExcludesAndSkips(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skip.tmp"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stats := runScan(t, Options{
		Roots:   []Root{{Path: root, Status: StatusIncluded}},
		Exclude: []string{"*.tmp"},
	})
	if stats.Files != 1 || stats.Skipped != 1 {
		t.Fatalf("files=%d skipped=%d", stats.Files, stats.Skipped)
	}
}

func TestScannerCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 40; i++ {
		dir := filepath.Join(root, "d", string(rune('a'+i%20)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f"), make([]byte, 1024), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sc := New(Options{Roots: []Root{{Path: root, Status: StatusIncluded}}, Concurrency: 2})
	done := make(chan Stats, 1)
	go func() { done <- sc.Run(ctx) }()
	select {
	case stats := <-done:
		if stats.Complete || !stats.Canceled {
			t.Fatalf("expected a canceled scan, got %+v", stats)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canceled scan did not return")
	}
}

func TestScannerVanishingFile(t *testing.T) {
	// A directory that disappears mid-scan must not crash the scanner.
	root := t.TempDir()
	dir := filepath.Join(root, "gone")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(dir)
	_, stats := runScan(t, Options{Roots: []Root{{Path: root, Status: StatusIncluded}}})
	if !stats.Complete {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestSortRowsAndTypeLabel(t *testing.T) {
	rows := []Row{
		{Name: "b.txt", Kind: KindFile, Size: 10, Files: 0},
		{Name: "A", Kind: KindDir, Size: 5, Files: 3},
		{Name: "c", Kind: KindFile, Size: 30},
	}
	SortRows(rows, SortName, false)
	if rows[0].Name != "A" {
		t.Fatalf("name sort head = %q", rows[0].Name)
	}
	SortRows(rows, SortCount, false)
	if rows[0].Name != "A" {
		t.Fatalf("count sort head = %q", rows[0].Name)
	}
	if got := TypeLabel("movie.MKV", KindFile); got != "MKV" {
		t.Fatalf("type = %q", got)
	}
	if got := TypeLabel("folder", KindDir); got != "DIR" {
		t.Fatalf("type = %q", got)
	}
	if got := TypeLabel("ARCHIVE.tar.gz", KindFile); got != "GZ" {
		t.Fatalf("type = %q", got)
	}
}

func BenchmarkScanFixture(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 40; i++ {
		dir := filepath.Join(root, "dir", string(rune('a'+i%20)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		for j := 0; j < 25; j++ {
			if err := os.WriteFile(filepath.Join(dir, "f"), make([]byte, 256), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc := New(Options{Roots: []Root{{Path: root, Status: StatusIncluded}}, Concurrency: 4})
		sc.Run(context.Background())
	}
}
