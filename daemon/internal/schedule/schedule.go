// Package schedule decides what a screen shows at a given moment from its
// manifest: the default target, unless a schedule covers now.
//
// A schedule runs on its days from Start to End in its time zone (else the
// device's, else UTC). End before Start runs past midnight into the next
// day; End equal to Start runs the whole day. Times are wall-clock times,
// so a schedule from 09:00 starts at nine whether or not the clocks changed
// overnight; a start that falls in a spring-forward gap starts when the
// clocks come out of it.
//
// When several schedules cover now, one aimed at the device itself beats
// one that reaches it through a group, and then the one that started most
// recently wins (ties go to the lower id, so the answer is stable).
package schedule

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Result is what to show and why.
type Result struct {
	Target devicewire.Target
	// ScheduleID is the schedule showing Target, or "" for the default.
	ScheduleID string
	// Until is when the answer may next change (zero: not within a week).
	Until time.Time
}

// horizon is how far ahead NextChange looks.
const horizon = 8 * 24 * time.Hour

// Resolve returns what m shows at now.
func Resolve(m *devicewire.Manifest, now time.Time) Result {
	res := Result{Target: devicewire.Target{Kind: devicewire.TargetNone}}
	if m == nil {
		return res
	}
	res.Target = m.Default
	var (
		best      *devicewire.Schedule
		bestStart time.Time
	)
	for i := range m.Schedules {
		s := &m.Schedules[i]
		start, ok := activeSince(s, zone(s, m), now)
		if !ok {
			continue
		}
		if best == nil || beats(s, start, best, bestStart) {
			best, bestStart = s, start
		}
	}
	if best != nil {
		res.Target, res.ScheduleID = best.Target, best.ID
	}
	res.Until = NextChange(m, now)
	return res
}

func beats(s *devicewire.Schedule, start time.Time, best *devicewire.Schedule, bestStart time.Time) bool {
	if (s.Scope == devicewire.ScopeDevice) != (best.Scope == devicewire.ScopeDevice) {
		return s.Scope == devicewire.ScopeDevice
	}
	if !start.Equal(bestStart) {
		return start.After(bestStart)
	}
	return s.ID < best.ID
}

// NextChange is the first moment after now when a schedule starts or ends,
// or zero when none does within a week.
func NextChange(m *devicewire.Manifest, now time.Time) time.Time {
	var next time.Time
	for i := range m.Schedules {
		s := &m.Schedules[i]
		sm, em, ok := window(s)
		if !ok {
			continue
		}
		loc := zone(s, m)
		local := now.In(loc)
		for d := -1; d <= 8; d++ {
			day := time.Date(local.Year(), local.Month(), local.Day()+d, 0, 0, 0, 0, loc)
			if !slices.Contains(s.Days, int(day.Weekday())) {
				continue
			}
			start, end := span(day, sm, em, loc)
			for _, t := range []time.Time{start, end} {
				if t.After(now) && t.Sub(now) <= horizon && (next.IsZero() || t.Before(next)) {
					next = t
				}
			}
		}
	}
	return next
}

// activeSince reports whether s covers now, and when the run covering it
// started.
func activeSince(s *devicewire.Schedule, loc *time.Location, now time.Time) (time.Time, bool) {
	sm, em, ok := window(s)
	if !ok {
		return time.Time{}, false
	}
	local := now.In(loc)
	for _, d := range []int{0, -1} {
		day := time.Date(local.Year(), local.Month(), local.Day()+d, 0, 0, 0, 0, loc)
		if !slices.Contains(s.Days, int(day.Weekday())) {
			continue
		}
		start, end := span(day, sm, em, loc)
		if !now.Before(start) && now.Before(end) {
			return start, true
		}
	}
	return time.Time{}, false
}

// span is the run of a schedule from sm to em minutes, starting on day.
func span(day time.Time, sm, em int, loc *time.Location) (time.Time, time.Time) {
	start := wall(day.Year(), day.Month(), day.Day(), sm, loc)
	endDay := day.Day()
	if em <= sm {
		endDay++
	}
	return start, wall(day.Year(), day.Month(), endDay, em, loc)
}

// wall is the moment a wall clock in loc shows mins minutes past midnight on
// a day. A time the clocks skip is when they come out of the gap; a time
// they show twice is the first of the two.
func wall(y int, mo time.Month, d, mins int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, mins/60, mins%60, 0, 0, loc)
	shows := func(v time.Time) bool { return v.Hour()*60+v.Minute() == mins%(24*60) && v.Day() == t.Day() }
	if !shows(t) {
		// Skipped: the transition is the start of t's zone period, or the
		// end of it when t landed before the gap.
		if start, end := t.ZoneBounds(); !start.IsZero() && start.After(t.Add(-3*time.Hour)) {
			return start
		} else if !end.IsZero() {
			return end
		}
		return t
	}
	for _, back := range []time.Duration{2 * time.Hour, time.Hour, 30 * time.Minute} {
		if v := t.Add(-back); shows(v) {
			return v
		}
	}
	return t
}

func window(s *devicewire.Schedule) (int, int, bool) {
	sm, ok1 := minutes(s.Start)
	em, ok2 := minutes(s.End)
	return sm, em, ok1 && ok2 && len(s.Days) > 0
}

// minutes parses HH:MM (24:00 is midnight at the end of the day).
func minutes(hhmm string) (int, bool) {
	h, m, ok := strings.Cut(hhmm, ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || mm < 0 || mm > 59 || hh > 24 || (hh == 24 && mm != 0) {
		return 0, false
	}
	return hh*60 + mm, true
}

func zone(s *devicewire.Schedule, m *devicewire.Manifest) *time.Location {
	for _, name := range []string{s.Timezone, m.Device.Timezone} {
		if name == "" {
			continue
		}
		if loc, err := Location(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

var (
	locMu sync.Mutex
	locs  = map[string]*time.Location{}
)

// Location loads an IANA zone, caching it.
func Location(name string) (*time.Location, error) {
	locMu.Lock()
	defer locMu.Unlock()
	if loc, ok := locs[name]; ok {
		return loc, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	locs[name] = loc
	return loc, nil
}
