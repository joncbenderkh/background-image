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
	u := ServiceUnit([]string{"/opt/bg image", "-config", "/100%/$HOME.toml"})
	if !strings.Contains(u, `ExecStart="/opt/bg image" "-config" "/100%%/$$HOME.toml"`+"\n") {
		t.Errorf("service unit:\n%s", u)
	}
}

func TestServiceUnitDisablesStartLimit(t *testing.T) {
	if u := ServiceUnit([]string{"/bin/true"}); !strings.Contains(u, "StartLimitIntervalSec=0\n") {
		t.Errorf("service unit keeps the default start limit:\n%s", u)
	}
}

func TestServiceUnitKeepsUnprefixedStderr(t *testing.T) {
	if u := ServiceUnit([]string{"/bin/true"}); !strings.Contains(u, "SyslogLevel=err\n") {
		t.Errorf("panics would fall below LogLevelMax:\n%s", u)
	}
}

func TestServiceUnitBoundsRunTime(t *testing.T) {
	if u := ServiceUnit([]string{"/bin/true"}); !strings.Contains(u, "TimeoutStartSec=30s\n") {
		t.Errorf("a hung run would block the timer forever:\n%s", u)
	}
}
