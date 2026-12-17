package liveness

import (
	"testing"
	"time"
)

func TestLivenessBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)
	seen := func(seconds int) *time.Time {
		at := now.Add(-time.Duration(seconds) * time.Second)
		return &at
	}
	for _, tc := range []struct {
		name                   string
		lastSeen, lastStatusAt *time.Time
		lastStatus             string
		want                   State
	}{
		{"2.9 intervals", seen(29), nil, "", Online},
		{"3 intervals", seen(30), nil, "", Stale},
		{"9.9 intervals", seen(99), nil, "", Stale},
		{"10 intervals", seen(100), nil, "", Offline},
		{"never seen", nil, nil, "", Offline},
		{"post LWT", seen(1), seen(0), "offline", Offline},
		{"equal LWT", seen(1), seen(1), "offline", Offline},
		{"telemetry after LWT", seen(1), seen(2), "offline", Online},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, staleAfter, offlineAfter := Status(tc.lastSeen, 10*time.Second, tc.lastStatus, tc.lastStatusAt, now)
			if state != tc.want || staleAfter != 30*time.Second || offlineAfter != 100*time.Second {
				t.Errorf("Status = %q, %s, %s, want %q, 30s, 100s", state, staleAfter, offlineAfter, tc.want)
			}
		})
	}
}
