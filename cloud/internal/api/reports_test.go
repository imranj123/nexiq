package api

import (
	"testing"
	"time"
)

func TestUptimeWithin(t *testing.T) {
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	window := 24 * time.Hour
	at := func(ago time.Duration) *time.Time { v := now.Add(-ago); return &v }

	cases := []struct {
		name     string
		online   bool
		session  time.Duration
		lastSeen *time.Time
		want     time.Duration
	}{
		{"online, session inside the window", true, 3 * time.Hour, at(0), 3 * time.Hour},
		{"online, session longer than the window", true, 72 * time.Hour, at(0), window},
		{"online, no telemetry counts the window", true, -time.Second, at(0), window},
		{"offline, session ended inside the window", false, 4 * time.Hour, at(5 * time.Hour), 4 * time.Hour},
		{"offline, session straddles the window start", false, 10 * time.Hour, at(20 * time.Hour), 4 * time.Hour},
		{"offline, session ended before the window", false, 2 * time.Hour, at(30 * time.Hour), 0},
		{"offline, no telemetry counts nothing", false, -time.Second, at(time.Hour), 0},
		{"offline, never seen counts nothing", false, time.Hour, nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := uptimeWithin(tc.online, tc.session, tc.lastSeen, now, window); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTelemetrySeconds(t *testing.T) {
	if got := telemetrySeconds(map[string]any{"uptime_sec": float64(90)}, "uptime_sec"); got != 90*time.Second {
		t.Fatalf("float: got %v", got)
	}
	if got := telemetrySeconds(map[string]any{}, "uptime_sec"); got >= 0 {
		t.Fatalf("missing: got %v, want negative", got)
	}
	if got := telemetrySeconds(map[string]any{"uptime_sec": "90"}, "uptime_sec"); got >= 0 {
		t.Fatalf("string: got %v, want negative", got)
	}
}
