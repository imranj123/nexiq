package billing_test

import (
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
)

func TestStageAt(t *testing.T) {
	now := time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		late time.Duration
		want billing.Stage
	}{
		{0, billing.Overdue},
		{13*day + 23*time.Hour, billing.Overdue},
		{14 * day, billing.Locked},
		{29 * day, billing.Locked},
		{30 * day, billing.Frozen},
		{400 * day, billing.Frozen},
		{-day, billing.Good}, // a date staff set in the future
	} {
		since := now.Add(-tc.late)
		if got := billing.StageAt(&since, now); got != tc.want {
			t.Errorf("%v late: %v, want %v", tc.late, got, tc.want)
		}
	}
	if got := billing.StageAt(nil, now); got != billing.Good {
		t.Errorf("not overdue: %v", got)
	}
	since := now.Add(-20 * day)
	d := billing.DunningAt(&since, now)
	if d.Stage != billing.Locked || !d.LocksAt.Equal(since.Add(14*day)) || !d.FreezesAt.Equal(since.Add(30*day)) {
		t.Errorf("dunning: %+v", d)
	}
	if billing.Frozen.String() != "frozen" || billing.Good.String() != "good" {
		t.Error("stage names")
	}
}

func TestStatusFromStripe(t *testing.T) {
	for in, want := range map[string]string{
		"trialing": billing.StatusTrialing, "active": billing.StatusActive,
		"past_due": billing.StatusPastDue, "unpaid": billing.StatusPastDue, "paused": billing.StatusPastDue,
		"canceled": billing.StatusCanceled, "incomplete_expired": billing.StatusCanceled,
	} {
		if got, ok := billing.StatusFromStripe(in); !ok || got != want {
			t.Errorf("%s: %q %v", in, got, ok)
		}
	}
	if _, ok := billing.StatusFromStripe("incomplete"); ok {
		t.Error("incomplete must leave the organization as it was")
	}
}

func TestMonthlyCents(t *testing.T) {
	if got := billing.MonthlyCents(2000, 3, "month"); got != 6000 {
		t.Errorf("monthly: %d", got)
	}
	if got := billing.MonthlyCents(24000, 2, "year"); got != 4000 {
		t.Errorf("yearly: %d", got)
	}
}
