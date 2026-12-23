// SPDX-License-Identifier: GPL-3.0-or-later

// Package units installs the user systemd service and timer that re-render
// the wallpaper, talking to systemd over D-Bus.
package units

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/dbus"
)

const (
	Service = "background-image.service"
	Timer   = "background-image.timer"
)

func ServiceUnit(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = execArg(a)
	}
	return fmt.Sprintf(`[Unit]
Description=Render the clock wallpaper onto the X root window
StartLimitIntervalSec=0

[Service]
Type=oneshot
TimeoutStartSec=30s
ExecStart=%s
SyslogLevel=err
LogLevelMax=notice
`, strings.Join(quoted, " "))
}

// execArg quotes one ExecStart argument and escapes systemd's % specifiers
// and $ variable expansion.
func execArg(a string) string {
	q := strings.ReplaceAll(strconv.Quote(a), "%", "%%")
	return strings.ReplaceAll(q, "$", "$$")
}

func TimerUnit(interval time.Duration) string {
	return fmt.Sprintf(`[Unit]
Description=Refresh the clock wallpaper every %v

[Timer]
OnActiveSec=0
OnUnitActiveSec=%dms
AccuracySec=1s

[Install]
WantedBy=timers.target
`, interval, interval.Milliseconds())
}

func Dir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "systemd", "user"), nil
}

// Install writes both units, enables the timer, reloads the user manager
// and restarts the timer so a changed interval takes effect.
func Install(ctx context.Context, execArgs []string, interval time.Duration) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]string{Service: ServiceUnit(execArgs), Timer: TimerUnit(interval)}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}

	conn, err := dbus.NewUserConnectionContext(ctx)
	if err != nil {
		return fmt.Errorf("connect to user systemd: %w", err)
	}
	defer conn.Close()
	if _, _, err := conn.EnableUnitFilesContext(ctx, []string{Timer}, false, true); err != nil {
		return fmt.Errorf("enable %s: %w", Timer, err)
	}
	// Reload after enabling: creating timers.target.wants changes the
	// directories systemd scans, which would leave both units stale.
	if err := conn.ReloadContext(ctx); err != nil {
		return fmt.Errorf("daemon-reload: %w", err)
	}
	done := make(chan string, 1)
	if _, err := conn.RestartUnitContext(ctx, Timer, "replace", done); err != nil {
		return fmt.Errorf("start %s: %w", Timer, err)
	}
	if result := <-done; result != "done" {
		return fmt.Errorf("start %s: %s", Timer, result)
	}
	return nil
}
