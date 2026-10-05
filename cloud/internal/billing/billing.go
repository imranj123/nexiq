// Package billing is what an organization pays for and what happens when it
// does not: plans' billing kinds, the trial rules, the signage-aware dunning
// stages, and the providers behind the Provider interface: Stripe
// (stripe.go) and payments.lk (package paymentslk).
//
// Screens are never blanked for money. An unpaid organization first sees a
// banner, then cannot edit, then cannot change anything; its screens keep
// playing what they have throughout.
package billing

import "time"

// Plan billing kinds: a provider, or manual. A provider's name is also its
// name in billing_provider and billing_events.
const (
	// Stripe plans are self-serve, billed through Stripe.
	Stripe = "stripe"
	// PaymentsLK plans are self-serve, billed through payments.lk (LKR).
	PaymentsLK = "paymentslk"
	// Manual plans are sales-led: invoiced outside the product.
	Manual = "manual"
)

// IsProvider reports whether kind is a billing provider (not manual).
func IsProvider(kind string) bool { return kind == Stripe || kind == PaymentsLK }

// Plan pricing.
const (
	// PerScreen bills one unit per claimed screen.
	PerScreen = "per_screen"
	// Flat bills the plan's price; its device limit caps the screens.
	Flat = "flat"
)

// Organization billing states (organizations.billing_status).
const (
	// StatusNone: the system does not bill it (created by staff, or a
	// contract managed by hand without a status).
	StatusNone = "none"
	// StatusPending: it chose a self-serve plan and has not added a card;
	// it can claim no screens until it does.
	StatusPending  = "pending"
	StatusTrialing = "trialing"
	StatusActive   = "active"
	StatusPastDue  = "past_due"
	StatusCanceled = "canceled"
)

// DefaultTrialScreens caps screens during a trial, unless the platform
// setting trial_screens says otherwise.
const DefaultTrialScreens = 1

// Dunning stages, from a late payment (or an ended trial) onwards.
const (
	// LockAfter is when editing stops.
	LockAfter = 14 * 24 * time.Hour
	// FreezeAfter is when content freezes: nothing but billing, reading
	// and releasing screens is allowed.
	FreezeAfter = 30 * 24 * time.Hour
)

// Stage is how far into dunning an organization is.
type Stage int

// Stages, in order.
const (
	// Good: paid up, trialing or not billed.
	Good Stage = iota
	// Overdue: a payment is late. The console shows a banner.
	Overdue
	// Locked: editing content, publishing and adding screens is refused.
	Locked
	// Frozen: screen settings, commands and team changes are refused too.
	Frozen
)

// String names the stage as the API reports it.
func (s Stage) String() string {
	switch s {
	case Overdue:
		return "overdue"
	case Locked:
		return "locked"
	case Frozen:
		return "frozen"
	}
	return "good"
}

// StageAt is the dunning stage at now of an organization overdue since
// pastDueSince (nil when it is not).
func StageAt(pastDueSince *time.Time, now time.Time) Stage {
	if pastDueSince == nil || now.Before(*pastDueSince) {
		return Good
	}
	switch late := now.Sub(*pastDueSince); {
	case late >= FreezeAfter:
		return Frozen
	case late >= LockAfter:
		return Locked
	}
	return Overdue
}

// Dunning describes an organization's stage and when the next one starts.
type Dunning struct {
	Stage Stage
	// Since is when payment became overdue; zero when Good.
	Since time.Time
	// LocksAt and FreezesAt are when editing stops and content freezes.
	LocksAt, FreezesAt time.Time
}

// DunningAt describes the dunning of an organization overdue since
// pastDueSince, at now.
func DunningAt(pastDueSince *time.Time, now time.Time) Dunning {
	d := Dunning{Stage: StageAt(pastDueSince, now)}
	if pastDueSince != nil {
		d.Since = *pastDueSince
		d.LocksAt = pastDueSince.Add(LockAfter)
		d.FreezesAt = pastDueSince.Add(FreezeAfter)
	}
	return d
}

// StatusFrom maps a provider's subscription status onto an organization's.
// Stripe and payments.lk name their states alike. ok is false for a status
// that says nothing yet (incomplete: the first payment is still being
// attempted), which leaves the organization as it was.
func StatusFrom(status string) (string, bool) {
	switch status {
	case "trialing":
		return StatusTrialing, true
	case "active":
		return StatusActive, true
	case "past_due", "unpaid", "paused":
		return StatusPastDue, true
	case "canceled", "incomplete_expired":
		return StatusCanceled, true
	}
	return "", false
}

// Owes reports whether an organization in status owes money: the dunning
// clock runs.
func Owes(status string) bool { return status == StatusPastDue || status == StatusCanceled }

// MonthlyCents normalises a recurring amount to a month: the MRR of
// quantity units at unitCents per interval ("month" or "year").
func MonthlyCents(unitCents int64, quantity int, interval string) int64 {
	total := unitCents * int64(quantity)
	if interval == "year" {
		return total / 12
	}
	return total
}
