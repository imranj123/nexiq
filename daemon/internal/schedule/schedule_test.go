package schedule

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/nexiq/signage/protocol/devicewire"
)

var (
	all      = []int{0, 1, 2, 3, 4, 5, 6}
	weekdays = []int{1, 2, 3, 4, 5}
)

func playlist(ref string) devicewire.Target {
	return devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: ref}
}

func manifest(tz string, s ...devicewire.Schedule) *devicewire.Manifest {
	return &devicewire.Manifest{
		Device:    devicewire.ManifestDevice{ID: "d", Timezone: tz},
		Default:   playlist("default"),
		Schedules: s,
	}
}

func at(t *testing.T, tz, s string) time.Time {
	t.Helper()
	loc, err := Location(tz)
	if err != nil {
		t.Fatal(err)
	}
	v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func layout(ref string) devicewire.Target {
	return devicewire.Target{Kind: devicewire.TargetLayout, Ref: ref}
}

func TestResolveMultipleLayoutDayparts(t *testing.T) {
	lunch := devicewire.Schedule{
		ID: "s-lunch", Days: all, Start: "11:00", End: "15:00",
		Target: layout("lunch"), Scope: devicewire.ScopeDevice,
	}
	dinner := devicewire.Schedule{
		ID: "s-dinner", Days: all, Start: "18:00", End: "22:00",
		Target: layout("dinner"), Scope: devicewire.ScopeDevice,
	}
	m := manifest("Europe/London", lunch, dinner)
	m.Default = layout("default")

	got := Resolve(m, at(t, "Europe/London", "2026-09-23 12:00"))
	if got.Target.Ref != "lunch" {
		t.Fatalf("lunch window: %+v", got.Target)
	}
	got = Resolve(m, at(t, "Europe/London", "2026-09-23 17:00"))
	if got.Target.Ref != "default" {
		t.Fatalf("between dayparts: %+v", got.Target)
	}
	got = Resolve(m, at(t, "Europe/London", "2026-09-23 19:00"))
	if got.Target.Ref != "dinner" {
		t.Fatalf("dinner window: %+v", got.Target)
	}
}

func TestResolveLayoutSchedule(t *testing.T) {
	lunch := devicewire.Schedule{ID: "s-lunch", Days: all, Start: "11:00", End: "15:00", Target: layout("lunch"), Scope: devicewire.ScopeDevice}
	m := manifest("Europe/London", lunch)
	m.Default = layout("default")

	got := Resolve(m, at(t, "Europe/London", "2026-09-23 12:00"))
	if got.Target.Ref != "lunch" {
		t.Fatalf("active layout schedule: %+v", got.Target)
	}
	got = Resolve(m, at(t, "Europe/London", "2026-09-23 16:00"))
	if got.Target.Ref != "default" {
		t.Fatalf("outside window: %+v", got.Target)
	}
}

func TestResolve(t *testing.T) {
	breakfast := devicewire.Schedule{ID: "s-breakfast", Days: all, Start: "06:00", End: "11:00", Target: playlist("breakfast"), Scope: devicewire.ScopeGroup}
	lunch := devicewire.Schedule{ID: "s-lunch", Days: weekdays, Start: "10:30", End: "14:00", Target: playlist("lunch"), Scope: devicewire.ScopeGroup}
	night := devicewire.Schedule{ID: "s-night", Days: []int{5}, Start: "22:00", End: "02:00", Target: playlist("night"), Scope: devicewire.ScopeGroup}
	mine := devicewire.Schedule{ID: "s-mine", Days: all, Start: "06:00", End: "07:00", Target: playlist("mine"), Scope: devicewire.ScopeDevice}
	allDay := devicewire.Schedule{ID: "s-allday", Days: []int{0}, Start: "00:00", End: "00:00", Target: playlist("sunday"), Scope: devicewire.ScopeGroup}
	tokyo := devicewire.Schedule{ID: "s-tokyo", Days: []int{3}, Start: "09:00", End: "10:00", Timezone: "Asia/Tokyo", Target: playlist("tokyo"), Scope: devicewire.ScopeGroup}
	m := manifest("Europe/London", breakfast, lunch, night, mine, allDay, tokyo)

	cases := []struct {
		name, when, want string
	}{
		{"before anything", "2026-09-23 05:59", "default"},
		{"breakfast starts on the minute", "2026-09-23 06:00", "mine"},
		{"the device's own schedule beats a group's", "2026-09-23 06:30", "mine"},
		{"breakfast alone", "2026-09-23 07:00", "breakfast"},
		{"the later start wins the overlap", "2026-09-23 10:45", "lunch"},
		{"lunch is weekdays only", "2026-09-26 10:45", "breakfast"},
		{"ends are exclusive", "2026-09-23 14:00", "default"},
		{"Friday night", "2026-09-25 23:00", "night"},
		{"runs past midnight into Saturday", "2026-09-26 01:59", "night"},
		{"and stops", "2026-09-26 02:00", "default"},
		{"no Thursday night", "2026-09-24 23:00", "default"},
		{"not after Thursday either", "2026-09-25 01:00", "default"},
		{"start equal to end is all day", "2026-09-27 23:59", "sunday"},
		{"a schedule's own zone", "2026-09-23 01:30", "tokyo"}, // 09:30 in Tokyo
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Resolve(m, at(t, "Europe/London", c.when))
			if got.Target.Ref != c.want {
				t.Fatalf("at %s: %s (%s), want %s", c.when, got.Target.Ref, got.ScheduleID, c.want)
			}
		})
	}
}

func TestDaylightSaving(t *testing.T) {
	// Europe/London springs forward at 01:00 on 29 March 2026 and falls back
	// at 02:00 on 25 October 2026.
	early := devicewire.Schedule{ID: "s", Days: all, Start: "01:30", End: "03:00", Target: playlist("early"), Scope: devicewire.ScopeGroup}
	nine := devicewire.Schedule{ID: "n", Days: all, Start: "09:00", End: "17:00", Target: playlist("nine"), Scope: devicewire.ScopeGroup}
	m := manifest("Europe/London", early, nine)

	// Wall-clock times: nine o'clock both sides of the change.
	for _, when := range []string{"2026-03-28 09:00", "2026-03-29 09:00", "2026-10-25 09:00", "2026-10-26 09:00"} {
		if got := Resolve(m, at(t, "Europe/London", when)); got.Target.Ref != "nine" {
			t.Errorf("%s: %s", when, got.Target.Ref)
		}
	}
	// 01:30 does not exist on 29 March: the run starts at 02:00 BST.
	gap := time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC) // 00:59 GMT
	if got := Resolve(m, gap); got.Target.Ref != "default" {
		t.Errorf("before the gap: %s", got.Target.Ref)
	}
	if got := Resolve(m, gap.Add(2*time.Minute)); got.Target.Ref != "early" { // 02:01 BST
		t.Errorf("after the gap: %s", got.Target.Ref)
	}
	// On 25 October 01:30 happens twice; the run covers both.
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC) // 01:30 BST
	for _, when := range []time.Time{first, first.Add(time.Hour)} {
		if got := Resolve(m, when); got.Target.Ref != "early" {
			t.Errorf("%s: %s", when, got.Target.Ref)
		}
	}
}

func TestNextChange(t *testing.T) {
	lunch := devicewire.Schedule{ID: "l", Days: weekdays, Start: "12:00", End: "14:00", Target: playlist("lunch"), Scope: devicewire.ScopeGroup}
	m := manifest("America/New_York", lunch)
	now := at(t, "America/New_York", "2026-09-25 13:00") // a Friday
	if got, want := Resolve(m, now).Until, at(t, "America/New_York", "2026-09-25 14:00"); !got.Equal(want) {
		t.Fatalf("until = %s, want %s", got, want)
	}
	after := at(t, "America/New_York", "2026-09-25 14:00")
	if got, want := NextChange(m, after), at(t, "America/New_York", "2026-09-28 12:00"); !got.Equal(want) {
		t.Fatalf("next after lunch = %s, want Monday noon %s", got, want)
	}
	if got := NextChange(manifest("UTC"), after); !got.IsZero() {
		t.Fatalf("no schedules: %s", got)
	}
}

func TestBadInputFallsBack(t *testing.T) {
	bad := []devicewire.Schedule{
		{ID: "a", Days: all, Start: "9am", End: "17:00", Target: playlist("x")},
		{ID: "b", Days: nil, Start: "00:00", End: "23:59", Target: playlist("x")},
		{ID: "c", Days: all, Start: "24:30", End: "01:00", Target: playlist("x")},
	}
	m := manifest("Not/AZone", bad...)
	if got := Resolve(m, time.Now()); got.Target.Ref != "default" {
		t.Fatalf("got %s", got.Target.Ref)
	}
	if got := Resolve(nil, time.Now()); got.Target.Kind != devicewire.TargetNone {
		t.Fatalf("nil manifest: %+v", got)
	}
	ok := devicewire.Schedule{ID: "d", Days: all, Start: "00:00", End: "24:00", Target: playlist("utc"), Scope: devicewire.ScopeGroup}
	if got := Resolve(manifest("Not/AZone", ok), time.Now()); got.Target.Ref != "utc" {
		t.Fatalf("an unknown zone should fall back to UTC: %s", got.Target.Ref)
	}
}
