// Package config loads and saves Disky's small user configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/AgentNex/Disky/internal/format"
)

// Config is the persisted user configuration. Every field has a safe default
// so a missing or partial file works.
type Config struct {
	Roots                 []string `json:"roots,omitempty"`
	Exclude               []string `json:"exclude,omitempty"`
	Concurrency           int      `json:"concurrency,omitempty"`
	ReducedMotion         bool     `json:"reduced_motion"`
	FollowMounts          bool     `json:"follow_mounts"`
	Units                 string   `json:"units,omitempty"`      // iec | si
	ColorMode             string   `json:"color_mode,omitempty"` // auto | none
	ConfirmStrict         bool     `json:"confirm_strict"`
	AllowProtectedDeletes bool     `json:"allow_protected_deletes"`
}

// Default returns the default configuration.
func Default() Config {
	return Config{
		Concurrency: 6,
		Units:       "iec",
		ColorMode:   "auto",
	}
}

// Path returns the config file location: $XDG_CONFIG_HOME/disky/config.json or
// ~/.config/disky/config.json.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "disky", "config.json"), nil
}

// Load reads the configuration, returning defaults when no file exists.
func Load() (Config, error) {
	cfg := Default()
	path, err := Path()
	if err != nil {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("config %s: %w", path, err)
	}
	cfg.Normalize()
	return cfg, nil
}

// Normalize clamps values into their supported ranges.
func (c *Config) Normalize() {
	if c.Concurrency <= 0 {
		c.Concurrency = 6
	}
	if c.Concurrency > 32 {
		c.Concurrency = 32
	}
	switch strings.ToLower(c.Units) {
	case "si":
		c.Units = "si"
	default:
		c.Units = "iec"
	}
	switch strings.ToLower(c.ColorMode) {
	case "none":
		c.ColorMode = "none"
	default:
		c.ColorMode = "auto"
	}
}

// Save writes the configuration atomically.
func (c Config) Save() (string, error) {
	c.Normalize()
	path, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

// UnitMode converts the configured unit string.
func (c Config) UnitMode() format.Units {
	if strings.EqualFold(c.Units, "si") {
		return format.SI
	}
	return format.IEC
}
