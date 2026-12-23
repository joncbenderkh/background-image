// SPDX-License-Identifier: GPL-3.0-or-later

package units

import (
	"strings"
	"testing"
	"time"
)

func TestTimerUnit(t *testing.T) {
	u := TimerUnit(90 * time.Second)
	for _, want := range []string{"OnActiveSec=0\n", "OnUnitActiveSec=90000ms\n", "AccuracySec=1s\n", "WantedBy=timers.target\n"} {
		if !strings.Contains(u, want) {
			t.Errorf("timer unit lacks %q:\n%s", want, u)
		}
	}
}

func TestServiceUnitQuotesArgs(t *testing.T) {
	u := ServiceUnit([]string{"/opt/bg image", "-config", "/c.toml"})
	if !strings.Contains(u, `ExecStart="/opt/bg image" "-config" "/c.toml"`+"\n") {
		t.Errorf("service unit:\n%s", u)
	}
}
