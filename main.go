// SPDX-License-Identifier: GPL-3.0-or-later

// Command background-image renders the date, a two-month calendar, the time
// in several zones and a fortune onto the X root window.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/joncbenderkh/background-image/internal/config"
	"github.com/joncbenderkh/background-image/internal/fortune"
	"github.com/joncbenderkh/background-image/internal/layout"
	"github.com/joncbenderkh/background-image/internal/render"
	"github.com/joncbenderkh/background-image/internal/units"
	"github.com/joncbenderkh/background-image/internal/xroot"
)

const version = "0.1.0"

func main() {
	if err := run(); err != nil {
		prefix := ""
		if os.Getenv("JOURNAL_STREAM") != "" {
			prefix = "<3>"
		}
		fmt.Fprintf(os.Stderr, "%sbackground-image: %v\n", prefix, err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", config.DefaultPath(), "path to the TOML config file")
	output := flag.String("o", "", "write a PNG to this path instead of setting the root window")
	size := flag.String("size", "1920x1080", "image size for -o, as WIDTHxHEIGHT")
	install := flag.Bool("install", false, "install and start the user systemd timer, then exit")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return nil
	}
	explicitConfig := false
	flag.Visit(func(f *flag.Flag) { explicitConfig = explicitConfig || f.Name == "config" })
	cfg, err := config.Load(*configPath, explicitConfig)
	if err != nil {
		return err
	}

	if *install {
		return installUnits(cfg, *configPath, explicitConfig)
	}

	painter, err := newPainter(cfg)
	if err != nil {
		return err
	}
	blocks, err := compose(cfg, time.Now())
	if err != nil {
		return err
	}

	if *output != "" {
		var w, h int
		if _, err := fmt.Sscanf(*size, "%dx%d", &w, &h); err != nil {
			return fmt.Errorf("-size %q: %w", *size, err)
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		painter.Paint(img, []image.Rectangle{img.Rect}, blocks)
		return writePNG(*output, img)
	}

	display, err := xroot.Open()
	if err != nil {
		return err
	}
	defer display.Close()
	img := image.NewRGBA(display.Size())
	painter.Paint(img, display.Monitors(), blocks)
	return display.SetBackground(img)
}

func newPainter(cfg config.Config) (render.Painter, error) {
	face, err := render.LoadFace(cfg.Font, cfg.FontSize)
	if err != nil {
		return render.Painter{}, err
	}
	fg, _ := config.ParseColor(cfg.Foreground)
	bg, _ := config.ParseColor(cfg.Background)
	return render.Painter{Face: face, Foreground: fg, Background: bg}, nil
}

func compose(cfg config.Config, now time.Time) ([]layout.Block, error) {
	firstWeekday, _ := cfg.FirstWeekday()
	zones := make([]layout.Zone, 0, len(cfg.TimeZones))
	for _, tz := range cfg.TimeZones {
		loc, _ := time.LoadLocation(tz.Zone)
		zones = append(zones, layout.Zone{Location: loc, Label: tz.Label})
	}

	blocks := []layout.Block{
		{layout.DateLine(now)},
		layout.Calendar(now, firstWeekday),
	}
	if len(zones) > 0 {
		blocks = append(blocks, layout.Block{layout.ZoneLine(now, zones)})
	}
	if f := cfg.Fortune; f.Enabled {
		text, err := fortune.Current(f.Dir, fortune.DefaultStatePath(), f.MaxLength, f.Rotate, now)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, layout.Block{layout.Plain("---------")}, layout.Wrap(text, f.Wrap))
	}
	return blocks, nil
}

func installUnits(cfg config.Config, configPath string, explicitConfig bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	args := []string{exe}
	if explicitConfig {
		abs, err := filepath.Abs(configPath)
		if err != nil {
			return err
		}
		args = append(args, "-config", abs)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := units.Install(ctx, args, cfg.Interval); err != nil {
		return err
	}
	fmt.Printf("installed %s and %s (every %v)\n", units.Service, units.Timer, cfg.Interval)
	return nil
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
