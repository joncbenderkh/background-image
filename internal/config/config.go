// SPDX-License-Identifier: GPL-3.0-or-later

// Package config loads the wallpaper settings from a YAML file.
package config

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/image/colornames"
)

type TimeZone struct {
	Zone  string `yaml:"zone"`
	Label string `yaml:"label"`
}

type Quote struct {
	Enabled bool   `yaml:"enabled"`
	URL     string `yaml:"url"`
	Wrap    int    `yaml:"wrap"`
}

type Config struct {
	Foreground string        `yaml:"foreground"`
	Background string        `yaml:"background"`
	Font       string        `yaml:"font"`
	FontSize   float64       `yaml:"font_size"`
	Interval   time.Duration `yaml:"interval"`
	WeekStart  string        `yaml:"week_start"`
	TimeZones  []TimeZone    `yaml:"timezones"`
	Quote      Quote         `yaml:"quote"`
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
	return filepath.Join(dir, "background-image", "config.yaml")
}

// legacyName is the TOML file read before the switch to YAML.
const legacyName = "config.toml"

// Load reads the YAML file at path over the defaults; a timezones list
// replaces the default list. A missing file at the default path yields the
// defaults; a missing file at an explicit path is an error. warnings name
// keys that match no setting (typos), and a leftover TOML config.
func Load(path string, explicit bool) (cfg Config, warnings []string, err error) {
	cfg = Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if !explicit && errors.Is(err, fs.ErrNotExist) {
			legacy := filepath.Join(filepath.Dir(path), legacyName)
			if _, statErr := os.Stat(legacy); statErr == nil {
				warnings = append(warnings, fmt.Sprintf("%s is no longer read; move its settings to %s (YAML)", legacy, path))
			}
			return cfg, warnings, cfg.Validate()
		}
		return cfg, nil, fmt.Errorf("config %s: %w", path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return cfg, nil, fmt.Errorf("config %s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return cfg, nil, cfg.Validate()
	}
	if err := doc.Decode(&cfg); err != nil {
		return cfg, nil, fmt.Errorf("config %s: %w", path, err)
	}
	for _, key := range unknownKeys(doc.Content[0], reflect.TypeOf(cfg), "") {
		warnings = append(warnings, fmt.Sprintf("config %s: unknown key %q ignored", path, key))
	}
	return cfg, warnings, cfg.Validate()
}

// unknownKeys lists the mapping keys under n that match no yaml-tagged
// field of t, as dotted paths, recursing into nested structs and lists.
func unknownKeys(n *yaml.Node, t reflect.Type, prefix string) []string {
	switch {
	case t.Kind() == reflect.Slice && n.Kind == yaml.SequenceNode:
		var unknown []string
		for _, item := range n.Content {
			unknown = append(unknown, unknownKeys(item, t.Elem(), prefix)...)
		}
		return unknown
	case t.Kind() != reflect.Struct || n.Kind != yaml.MappingNode:
		return nil
	}
	fields := map[string]reflect.Type{}
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		fields[name] = t.Field(i).Type
	}
	var unknown []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i].Value
		field, ok := fields[key]
		if !ok {
			unknown = append(unknown, prefix+key)
			continue
		}
		unknown = append(unknown, unknownKeys(n.Content[i+1], field, prefix+key+".")...)
	}
	return unknown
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
