package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalize(t *testing.T) {
	c := Config{}
	c.Normalize()
	if c.Concurrency != 6 || c.Units != "iec" || c.ColorMode != "auto" {
		t.Fatalf("normalize = %+v", c)
	}
	c = Config{Concurrency: 999, Units: "SI", ColorMode: "none"}
	c.Normalize()
	if c.Concurrency != 32 || c.Units != "si" || c.UnitMode().String() != "SI" {
		t.Fatalf("normalize = %+v", c)
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Concurrency != 6 {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := Default()
	cfg.Exclude = []string{"node_modules", "*.tmp"}
	cfg.ReducedMotion = true
	path, err := cfg.Save()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.ReducedMotion || len(got.Exclude) != 2 {
		t.Fatalf("round trip = %+v", got)
	}
	// A corrupt file must not silently wipe settings; it reports an error.
	if err := os.WriteFile(filepath.Join(dir, "disky", "config.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected a parse error")
	}
}
