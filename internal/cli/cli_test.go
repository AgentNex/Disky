package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	code = Run(args, &out, &errs)
	return code, out.String(), errs.String()
}

func TestVersionAndHelp(t *testing.T) {
	code, out, _ := run(t, "--version")
	if code != 0 || !strings.HasPrefix(out, "dsc ") {
		t.Fatalf("version = %d %q", code, out)
	}
	code, out, _ = run(t, "--help")
	if code != 0 || !strings.Contains(out, "Usage:") || !strings.Contains(out, "Storage scope") {
		t.Fatalf("help = %d %q", code, out)
	}
	code, out, _ = run(t, "version")
	if code != 0 || !strings.Contains(out, "android/arm64") && !strings.Contains(out, "linux/") && !strings.Contains(out, "darwin/") {
		t.Fatalf("version subcommand = %d %q", code, out)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, errs := run(t, "frobnicate")
	if code != 2 || !strings.Contains(errs, "unknown command") {
		t.Fatalf("unknown = %d %q", code, errs)
	}
}

func TestRootsJSON(t *testing.T) {
	dir := t.TempDir()
	code, out, errs := run(t, "roots", "--json", "--root", dir)
	if code != 0 {
		t.Fatalf("roots = %d %s", code, errs)
	}
	var roots []struct {
		Path   string
		Status string
	}
	if err := json.Unmarshal([]byte(out), &roots); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(roots) != 1 || roots[0].Status != "included" {
		t.Fatalf("roots = %+v", roots)
	}
}

func TestNoTUISummary(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), bytes.Repeat([]byte("x"), 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := run(t, "scan", "--root", dir, "--no-tui", "--units", "iec")
	if code != 0 {
		t.Fatalf("scan = %d %s", code, errs)
	}
	for _, want := range []string{"Disky scan summary", "total", "largest files", "a.bin"} {
		if !strings.Contains(out, want) {
			t.Fatalf("summary missing %q:\n%s", want, out)
		}
	}
}

func TestMissingRootFails(t *testing.T) {
	code, _, errs := run(t, "scan", "--root", filepath.Join(t.TempDir(), "nope"), "--no-tui")
	if code != 1 {
		t.Fatalf("missing root exit = %d", code)
	}
	if !strings.Contains(errs, "no readable storage roots") {
		t.Fatalf("stderr = %q", errs)
	}
}

func TestConfigCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	code, out, _ := run(t, "config", "path")
	if code != 0 || !strings.Contains(out, "config.json") {
		t.Fatalf("config path = %d %q", code, out)
	}
}
