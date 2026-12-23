// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestParseColor(t *testing.T) {
	cases := map[string]color.RGBA{
		"white":   {0xff, 0xff, 0xff, 0xff},
		"#000":    {0, 0, 0, 0xff},
		"#1a2B3c": {0x1a, 0x2b, 0x3c, 0xff},
	}
	for in, want := range cases {
		if got, err := ParseColor(in); err != nil || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "#12", "#gggggg", "nocolor"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) accepted", bad)
		}
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	body := `foreground = "#00ff00"
interval = "30s"
[quote]
enabled = false
[[timezones]]
zone = "UTC"
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Foreground != "#00ff00" || cfg.Background != "black" {
		t.Errorf("colors %q/%q", cfg.Foreground, cfg.Background)
	}
	if cfg.Interval != 30*time.Second || cfg.Quote.Enabled || cfg.Quote.Wrap != 80 {
		t.Errorf("got %+v", cfg)
	}
	if len(cfg.TimeZones) != 1 || cfg.TimeZones[0] != (TimeZone{Zone: "UTC"}) {
		t.Errorf("timezones %+v", cfg.TimeZones)
	}
}

func TestLoadMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.toml")
	if _, _, err := Load(missing, false); err != nil {
		t.Errorf("implicit missing config: %v", err)
	}
	if _, _, err := Load(missing, true); err == nil {
		t.Error("explicit missing config accepted")
	}
}

func TestValidateRejects(t *testing.T) {
	for name, mutate := range map[string]func(*Config){
		"color":      func(c *Config) { c.Background = "nope" },
		"interval":   func(c *Config) { c.Interval = 0 },
		"week":       func(c *Config) { c.WeekStart = "friday" },
		"zone":       func(c *Config) { c.TimeZones = []TimeZone{{Zone: "Mars/Olympus"}} },
		"quote url":  func(c *Config) { c.Quote.URL = "dummyjson.com/quotes/random" },
		"quote wrap": func(c *Config) { c.Quote.Wrap = 0 },
	} {
		cfg := Default()
		mutate(&cfg)
		if cfg.Validate() == nil {
			t.Errorf("%s: invalid config accepted", name)
		}
	}
}

func TestLoadKeepsDefaultZonesWhenUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(`background = "navy"`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TimeZones) != len(Default().TimeZones) || cfg.TimeZones[0] != Default().TimeZones[0] {
		t.Errorf("timezones %+v", cfg.TimeZones)
	}
}

func TestLoadReportsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("fontsize = 48\n[fortunes]\nenabled = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, unknown, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(unknown, []string{"fontsize", "fortunes", "fortunes.enabled"}) {
		t.Errorf("unknown keys %q", unknown)
	}
}
