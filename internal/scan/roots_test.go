package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverTermuxLayout(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "files", "home")
	prefix := filepath.Join(base, "files", "usr")
	sharedBase := t.TempDir()
	shared := filepath.Join(sharedBase, "shared")

	for _, dir := range []string{home, prefix, shared, filepath.Join(home, "storage")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(shared, filepath.Join(home, "storage", "shared")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if err := os.Symlink(filepath.Join(base, "nope"), filepath.Join(home, "storage", "downloads")); err != nil {
		t.Fatal(err)
	}

	roots := Discover(DiscoverOptions{Home: home, Prefix: prefix})

	var included []Root
	var covered, missing []Root
	for _, r := range roots {
		switch r.Status {
		case StatusIncluded:
			included = append(included, r)
		case StatusCovered:
			covered = append(covered, r)
		case StatusMissing:
			missing = append(missing, r)
		}
	}

	// App data contains home and prefix, so it is the single app-data root.
	var hasAppData bool
	var hasShared bool
	for _, r := range included {
		if r.Source == "app-data" && r.Path == base {
			hasAppData = true
		}
		if r.Source == "shared" && r.Path == shared {
			hasShared = true
		}
	}
	if !hasAppData {
		t.Fatalf("app data root missing from %+v", included)
	}
	if !hasShared {
		t.Fatalf("shared storage missing from %+v", included)
	}
	if len(covered) < 2 {
		t.Fatalf("home and prefix should be reported as covered: %+v", covered)
	}
	foundBroken := false
	for _, m := range missing {
		if strings.Contains(m.Path, "downloads") {
			foundBroken = true
		}
	}
	if !foundBroken {
		t.Fatalf("broken storage link not reported: %+v", missing)
	}
}

func TestDiscoverExplicitOnly(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	nested := filepath.Join(a, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	roots := Discover(DiscoverOptions{Explicit: []string{b, nested, a}, Home: "/nonexistent"})
	included := IncludedRoots(roots)
	if len(included) != 2 {
		t.Fatalf("included = %+v", included)
	}
	for _, r := range roots {
		if r.Path == nested && r.Status != StatusCovered {
			t.Fatalf("nested root should be covered, got %+v", r)
		}
	}
}

func TestDiscoverUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	roots := Discover(DiscoverOptions{Explicit: []string{locked}})
	if len(roots) != 1 || roots[0].Status != StatusUnreadable {
		t.Fatalf("got %+v", roots)
	}
}

func TestDiscoverMissingAndDangerous(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	roots := Discover(DiscoverOptions{Explicit: []string{missing, "/proc"}})
	var sawMissing, sawSkipped bool
	for _, r := range roots {
		if r.Path == missing && r.Status == StatusMissing {
			sawMissing = true
		}
		if r.Path == "/proc" && r.Status == StatusSkipped {
			sawSkipped = true
		}
	}
	if !sawMissing || !sawSkipped {
		t.Fatalf("got %+v", roots)
	}
	if len(IncludedRoots(roots)) != 0 {
		t.Fatal("no root should be included")
	}
}

func TestTermuxAppData(t *testing.T) {
	cases := map[string]string{
		"/data/data/com.termux/files/usr": "/data/data/com.termux",
		"/usr":                            "",
		"":                                "",
		"/data/data/com.termux/files":     "",
	}
	for in, want := range cases {
		if got := termuxAppData(in); got != want {
			t.Errorf("termuxAppData(%q) = %q, want %q", in, got, want)
		}
	}
}
