// Package ota is the arithmetic of staged OS rollouts: which screens a
// stage reaches, whether a release is newer than what a screen runs, and
// when a rollout's failures mean it must stop. The engine that acts on it
// is the ota_rollout job (internal/jobs); the wire messages are
// devicewire's ota_offer, ota_cancel and ota_state.
package ota

import (
	"crypto/sha256"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode"
)

// Buckets divides a fleet into cohorts: a screen is in a stage at p percent
// when its bucket is below p × Buckets / 100.
const Buckets = 10000

// Bucket is a screen's place in a rollout's cohorts, stable for the rollout
// and independent between rollouts (so the same screens are not always
// first).
func Bucket(rolloutID, deviceID string) int {
	sum := sha256.Sum256([]byte(rolloutID + ":" + deviceID))
	return int(binary.BigEndian.Uint32(sum[:4]) % Buckets)
}

// InStage reports whether a screen is in a rollout's cohort at percent.
func InStage(rolloutID, deviceID string, percent int) bool {
	if percent >= 100 {
		return true
	}
	return Bucket(rolloutID, deviceID) < percent*Buckets/100
}

// Compare orders two OS versions: negative when a is older than b, zero
// when equal, positive when newer. Versions are compared in runs of digits
// (numerically) and of anything else (as text), so 2026.10.2 < 2026.10.10
// and 1.2 < 1.2.1. A pre-release suffix after "-" sorts before the release
// (1.2.0-rc1 < 1.2.0). An empty version is older than any other.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return -1
	}
	if b == "" {
		return 1
	}
	aMain, aPre, _ := strings.Cut(a, "-")
	bMain, bPre, _ := strings.Cut(b, "-")
	if c := compareRuns(aMain, bMain); c != 0 {
		return c
	}
	switch {
	case aPre == bPre:
		return 0
	case aPre == "":
		return 1
	case bPre == "":
		return -1
	}
	return compareRuns(aPre, bPre)
}

func compareRuns(a, b string) int {
	ra, rb := runs(a), runs(b)
	for i := 0; i < len(ra) || i < len(rb); i++ {
		if i >= len(ra) {
			return -1
		}
		if i >= len(rb) {
			return 1
		}
		x, y := ra[i], rb[i]
		nx, ex := strconv.ParseUint(x, 10, 64)
		ny, ey := strconv.ParseUint(y, 10, 64)
		switch {
		case ex == nil && ey == nil:
			if nx != ny {
				if nx < ny {
					return -1
				}
				return 1
			}
		case ex == nil:
			return 1 // a number sorts after text: 1.2.3 > 1.2.x
		case ey == nil:
			return -1
		default:
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
		}
	}
	return 0
}

// runs splits a version into its digit and non-digit parts, dropping
// separators.
func runs(v string) []string {
	var out []string
	var cur strings.Builder
	digit := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range v {
		switch {
		case r == '.' || r == '_' || r == '+' || r == '~':
			flush()
		case unicode.IsDigit(r) != digit && cur.Len() > 0:
			flush()
			fallthrough
		default:
			digit = unicode.IsDigit(r)
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

// Health is a rollout's record so far.
type Health struct {
	Succeeded, Failed, RolledBack int
}

// Thresholds are when a rollout halts itself.
type Thresholds struct {
	MaxFailureRate, MaxRollbackRate float64
	// MinSample is how many attempts must have finished before the rates
	// mean anything.
	MinSample int
}

// HaltReason says why a rollout must halt, or "" when it may go on.
func HaltReason(h Health, t Thresholds) string {
	finished := h.Succeeded + h.Failed + h.RolledBack
	if finished == 0 || finished < t.MinSample {
		return ""
	}
	if r := float64(h.RolledBack) / float64(finished); r > t.MaxRollbackRate {
		return "rollback rate " + percent(r) + " is over " + percent(t.MaxRollbackRate)
	}
	if r := float64(h.Failed) / float64(finished); r > t.MaxFailureRate {
		return "failure rate " + percent(r) + " is over " + percent(t.MaxFailureRate)
	}
	return ""
}

func percent(r float64) string {
	return strconv.FormatFloat(r*100, 'f', 1, 64) + "%"
}

// ValidStages reports whether stages are percentages that rise to 100.
func ValidStages(stages []int32) bool {
	if len(stages) == 0 || len(stages) > 10 || stages[len(stages)-1] != 100 {
		return false
	}
	prev := int32(0)
	for _, s := range stages {
		if s <= prev || s > 100 {
			return false
		}
		prev = s
	}
	return true
}
