// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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

// writeConfig writes body as config.yaml in a fresh directory.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadOverridesDefaults(t *testing.T) {
	path := writeConfig(t, `foreground: "#00ff00"
font: ""
font_size: 28
interval: 30s
week_start: monday
quote:
  enabled: false
timezones:
  - zone: UTC
`)
	cfg, warnings, err := Load(path, true)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Load: %v, warnings %q", err, warnings)
	}
	if cfg.Foreground != "#00ff00" || cfg.Background != "black" || cfg.Font != "" || cfg.FontSize != 28 {
		t.Errorf("got %+v", cfg)
	}
	if cfg.Interval != 30*time.Second || cfg.WeekStart != "monday" || cfg.Quote.Enabled || cfg.Quote.Wrap != 80 {
		t.Errorf("got %+v", cfg)
	}
	if len(cfg.TimeZones) != 1 || cfg.TimeZones[0] != (TimeZone{Zone: "UTC"}) {
		t.Errorf("timezones %+v", cfg.TimeZones)
	}
}

func TestLoadMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.yaml")
	if _, _, err := Load(missing, false); err != nil {
		t.Errorf("implicit missing config: %v", err)
	}
	if _, _, err := Load(missing, true); err == nil {
		t.Error("explicit missing config accepted")
	}
}

func TestLoadEmptyFileUsesDefaults(t *testing.T) {
	cfg, warnings, err := Load(writeConfig(t, "# nothing set\n"), true)
	if err != nil || len(warnings) != 0 || cfg.FontSize != Default().FontSize {
		t.Errorf("got %+v, %q, %v", cfg, warnings, err)
	}
}

func TestLoadWarnsAboutLeftoverTOML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("font_size = 40\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, warnings, err := Load(filepath.Join(dir, "config.yaml"), false)
	if err != nil || cfg.FontSize != Default().FontSize {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "config.toml is no longer read") {
		t.Errorf("warnings %q", warnings)
	}
}

func TestLoadRejectsBadYAML(t *testing.T) {
	for name, body := range map[string]string{
		"syntax":            "timezones: [",
		"bare int duration": "interval: 10\n",
		"wrong type":        "font_size: big\n",
	} {
		if _, _, err := Load(writeConfig(t, body), true); err == nil {
			t.Errorf("%s accepted", name)
		}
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
	cfg, _, err := Load(writeConfig(t, "background: navy\n"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.TimeZones, Default().TimeZones) {
		t.Errorf("timezones %+v", cfg.TimeZones)
	}
}

func TestLoadReportsUnknownKeys(t *testing.T) {
	path := writeConfig(t, `fontsize: 48
fortune:
  enabled: false
quote:
  urll: https://example.com
timezones:
  - zone: UTC
    lable: Z
`)
	_, warnings, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"fontsize", "fortune", "quote.urll", "timezones.lable"}
	if len(warnings) != len(want) {
		t.Fatalf("warnings %q, want one per key in %q", warnings, want)
	}
	for i, key := range want {
		if !strings.Contains(warnings[i], `unknown key "`+key+`"`) {
			t.Errorf("warning %d = %q, want key %q", i, warnings[i], key)
		}
	}
}

func TestExampleConfigMatchesDefaults(t *testing.T) {
	cfg, warnings, err := Load(filepath.Join("..", "..", "config.example.yaml"), true)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Load: %v, warnings %q", err, warnings)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("example config\n%+v\ndiffers from defaults\n%+v", cfg, Default())
	}
}
