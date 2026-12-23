// SPDX-License-Identifier: GPL-3.0-or-later

// Package config loads the wallpaper settings from a TOML file.
package config

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"golang.org/x/image/colornames"
)

type TimeZone struct {
	Zone  string `toml:"zone"`
	Label string `toml:"label"`
}

type Quote struct {
	Enabled bool   `toml:"enabled"`
	URL     string `toml:"url"`
	Wrap    int    `toml:"wrap"`
}

type Config struct {
	Foreground string        `toml:"foreground"`
	Background string        `toml:"background"`
	Font       string        `toml:"font"`
	FontSize   float64       `toml:"font_size"`
	Interval   time.Duration `toml:"interval"`
	WeekStart  string        `toml:"week_start"`
	TimeZones  []TimeZone    `toml:"timezones"`
	Quote      Quote         `toml:"quote"`
}

func Default() Config {
	return Config{
		Foreground: "white",
		Background: "black",
		Font:       "/usr/share/fonts/google-noto-vf/NotoSansMono[wght].ttf",
		FontSize:   32,
		Interval:   10 * time.Second,
		WeekStart:  "sunday",
		TimeZones: []TimeZone{
			{Zone: "Asia/Bangkok", Label: "ICT"},
			{Zone: "America/New_York"},
		},
		Quote: Quote{
			Enabled: true,
			URL:     "https://dummyjson.com/quotes/random",
			Wrap:    80,
		},
	}
}

// StateDir holds what the wallpaper keeps between runs: the day's quote,
// and the run lock when XDG_RUNTIME_DIR is unset.
func StateDir() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(dir, "background-image")
}

func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "background-image", "config.toml")
}

// Load reads path over the defaults; a timezones list replaces the default
// list rather than merging into it. A missing file at the default path
// yields the defaults; a missing file at an explicit path is an error.
// unknown lists keys in the file that match no setting, such as typos.
func Load(path string, explicit bool) (cfg Config, unknown []string, err error) {
	cfg = Default()
	cfg.TimeZones = nil
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		if !explicit && errors.Is(err, fs.ErrNotExist) {
			defaults := Default()
			return defaults, nil, defaults.Validate()
		}
		return cfg, nil, fmt.Errorf("config %s: %w", path, err)
	}
	if !md.IsDefined("timezones") {
		cfg.TimeZones = Default().TimeZones
	}
	for _, key := range md.Undecoded() {
		unknown = append(unknown, key.String())
	}
	return cfg, unknown, cfg.Validate()
}

func (c Config) Validate() error {
	if _, err := ParseColor(c.Foreground); err != nil {
		return fmt.Errorf("foreground: %w", err)
	}
	if _, err := ParseColor(c.Background); err != nil {
		return fmt.Errorf("background: %w", err)
	}
	if c.FontSize <= 0 {
		return fmt.Errorf("font_size must be positive, got %v", c.FontSize)
	}
	if c.Interval < time.Second {
		return fmt.Errorf("interval must be at least 1s, got %v", c.Interval)
	}
	if _, err := c.FirstWeekday(); err != nil {
		return err
	}
	for _, tz := range c.TimeZones {
		if _, err := time.LoadLocation(tz.Zone); err != nil {
			return fmt.Errorf("timezone %q: %w", tz.Zone, err)
		}
	}
	if c.Quote.Enabled {
		if c.Quote.Wrap <= 0 {
			return errors.New("quote wrap must be positive")
		}
		if u, err := url.Parse(c.Quote.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("quote url must be an http(s) URL, got %q", c.Quote.URL)
		}
	}
	return nil
}

func (c Config) FirstWeekday() (time.Weekday, error) {
	switch strings.ToLower(c.WeekStart) {
	case "sunday":
		return time.Sunday, nil
	case "monday":
		return time.Monday, nil
	}
	return 0, fmt.Errorf("week_start must be sunday or monday, got %q", c.WeekStart)
}

// ParseColor accepts an SVG color name or #rgb / #rrggbb hex.
func ParseColor(s string) (color.RGBA, error) {
	if c, ok := colornames.Map[strings.ToLower(s)]; ok {
		return c, nil
	}
	hex, ok := strings.CutPrefix(s, "#")
	if !ok || (len(hex) != 3 && len(hex) != 6) {
		return color.RGBA{}, fmt.Errorf("unknown color %q", s)
	}
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("unknown color %q", s)
	}
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, nil
}
