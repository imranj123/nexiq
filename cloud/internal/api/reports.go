package api

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
)

// uptimeWindow is the period the uptime report covers.
const uptimeWindow = 24 * time.Hour

func (s *server) registerReports(api huma.API) {
	huma.Register(api, operation("get-plays-report", http.MethodGet, "/v1/reports/plays",
		"Proof of play", "reports"), s.playsReport)
	huma.Register(api, operation("get-uptime-report", http.MethodGet, "/v1/reports/uptime",
		"Screen uptime over the last day", "reports"), s.uptimeReport)
	huma.Register(api, operation("get-fleet-report", http.MethodGet, "/v1/reports/fleet",
		"Claimed and online screens over time", "reports"), s.fleetReport)
}

// FleetReport is the organization's fleet now and hourly before.
type FleetReport struct {
	Claimed int                `json:"claimed" doc:"Screens in the organization now."`
	Online  int                `json:"online" doc:"Of those, connected now."`
	History []store.FleetPoint `json:"history" doc:"Hourly counts, oldest first. Hours without screens are absent. Counted for the whole organization, so empty for a member limited to some workspaces."`
}

func (s *server) fleetReport(ctx context.Context, in *SeriesQuery) (*bodyOut[FleetReport], error) {
	org := orgID(ctx)
	if caller(ctx).Workspaces() != nil {
		devices, err := s.visibleDevices(ctx)
		if err != nil {
			return nil, err
		}
		out := FleetReport{Claimed: len(devices), History: []store.FleetPoint{}}
		for _, d := range devices {
			if d.Online {
				out.Online++
			}
		}
		return &bodyOut[FleetReport]{Body: out}, nil
	}
	usage, err := s.store.OrgUsage(ctx, org)
	if err != nil {
		return nil, err
	}
	days := in.Days
	if days > 30 {
		days = 30
	}
	history, err := s.store.FleetHistory(ctx, org, seriesStart(days))
	if err != nil {
		return nil, err
	}
	return &bodyOut[FleetReport]{Body: FleetReport{Claimed: usage.Devices, Online: usage.OnlineDevices, History: history}}, nil
}

// PlaysQuery narrows the plays report.
type PlaysQuery struct {
	From       time.Time `query:"from" doc:"Plays that started at or after this (default: 7 days ago)."`
	To         time.Time `query:"to" doc:"Plays that started before this (default: now)."`
	DeviceID   string    `query:"device_id" maxLength:"128" doc:"Only this screen's plays."`
	PlaylistID string    `query:"playlist_id" maxLength:"128" doc:"Only this playlist's plays."`
	Limit      int       `query:"limit" minimum:"1" maximum:"500" default:"100" doc:"How many of the newest plays to list; the summary counts them all."`
}

// playsReport is proof of play: what screens reported showing, newest
// first, and totals over the period. A member limited to some workspaces
// sees only their screens' plays.
func (s *server) playsReport(ctx context.Context, in *PlaysQuery) (*bodyOut[PlaysReport], error) {
	now := time.Now()
	f := store.PlayFilter{From: in.From, To: in.To, DeviceID: in.DeviceID, PlaylistID: in.PlaylistID}
	if f.To.IsZero() {
		f.To = now
	}
	if f.From.IsZero() {
		f.From = f.To.Add(-7 * 24 * time.Hour)
	}
	if !f.From.Before(f.To) {
		return nil, problem(http.StatusBadRequest, CodeBadRequest, "from must be before to.")
	}
	if caller(ctx).Workspaces() != nil {
		devices, err := s.visibleDevices(ctx)
		if err != nil {
			return nil, err
		}
		f.Devices = make([]string, len(devices))
		for i, d := range devices {
			f.Devices[i] = d.ID
		}
	}
	limit := in.Limit
	if limit == 0 {
		limit = 100
	}
	plays, sum, err := s.store.Plays(ctx, orgID(ctx), f, limit)
	if err != nil {
		return nil, err
	}
	out := PlaysReport{Plays: make([]PlayEvent, len(plays)), Summary: PlaysSummary{TotalPlays: sum.Plays, Devices: sum.Devices}}
	if sum.Screens > 0 {
		out.Summary.CoveragePct = math.Round(float64(sum.Devices)/float64(sum.Screens)*1000) / 10
	}
	for i, p := range plays {
		out.Plays[i] = PlayEvent{
			ID: p.DeviceID + ":" + strconv.FormatInt(p.Seq, 10), DeviceID: p.DeviceID, DeviceName: p.DeviceName,
			PlaylistID: p.PlaylistID, ItemID: p.ItemID, PlayedAt: p.StartedAt.UTC().Format(time.RFC3339),
			DurationSec: float64(p.DurationMS) / 1000,
		}
	}
	return &bodyOut[PlaysReport]{Body: out}, nil
}

// uptimeReport tells, for each screen, how much of the last day it was up,
// from what the cloud knows today: its current session's length (telemetry
// uptime_sec), whether it is online, and when it was last seen. There is no
// stored history yet, so it is the latest session within the window.
func (s *server) uptimeReport(ctx context.Context, _ *struct{}) (*bodyOut[UptimeReport], error) {
	devices, err := s.visibleDevices(ctx)
	if err != nil {
		return nil, err
	}
	at := time.Now().UTC()
	out := UptimeReport{Devices: make([]UptimeDevice, 0, len(devices)), WindowHours: uptimeWindow.Hours()}
	for _, d := range devices {
		up := uptimeWithin(d.Online, telemetrySeconds(d.Telemetry, "uptime_sec"), d.LastSeen, at, uptimeWindow)
		hours := up.Hours()
		out.Devices = append(out.Devices, UptimeDevice{
			DeviceID:      d.ID,
			Name:          d.Name,
			Online:        d.Online,
			UptimePct:     int(math.Round(hours / uptimeWindow.Hours() * 100)),
			OnlineHours:   math.Round(hours*10) / 10,
			ExpectedHours: uptimeWindow.Hours(),
		})
	}
	return &bodyOut[UptimeReport]{Body: out}, nil
}

// visibleDevices lists the organization's screens the caller may see.
func (s *server) visibleDevices(ctx context.Context) ([]*store.Device, error) {
	devices, err := s.store.ListDevices(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(devices, func(d *store.Device) bool { return !inScope(ctx, d.WorkspaceID) }), nil
}

// uptimeWithin is how much of the window before now a screen was up, given
// its current (or last) session length and whether it is online.
//
// An online screen has been up for session and still is. An offline one was
// up for session until lastSeen. A negative session means no telemetry: an
// online screen counts as up for the whole window, an offline one as not up
// at all, since nothing says when it ran.
func uptimeWithin(online bool, session time.Duration, lastSeen *time.Time, now time.Time, window time.Duration) time.Duration {
	start := now.Add(-window)
	var from, to time.Time
	switch {
	case online && session < 0:
		return window
	case online:
		from, to = now.Add(-session), now
	case session < 0 || lastSeen == nil:
		return 0
	default:
		from, to = lastSeen.Add(-session), *lastSeen
	}
	if from.Before(start) {
		from = start
	}
	if to.After(now) {
		to = now
	}
	if !to.After(from) {
		return 0
	}
	return to.Sub(from)
}

// telemetrySeconds reads a numeric telemetry field as a duration, or -1s when
// it is missing or not a number.
func telemetrySeconds(telemetry map[string]any, key string) time.Duration {
	switch v := telemetry[key].(type) {
	case float64:
		return time.Duration(v * float64(time.Second))
	case int:
		return time.Duration(v) * time.Second
	default:
		return -time.Second
	}
}
