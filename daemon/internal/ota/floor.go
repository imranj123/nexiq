package ota

import (
	"strconv"
	"strings"
)

// olderThanRunning reports whether an offered version is below the floor
// RAUC enforces at install (min-bundle-version: the running version, set by
// post-build.sh), so a screen refuses it before downloading it. Only semantic
// versions are compared, as RAUC does; a 0.0.0 pre-release sets no floor
// (post-build leaves it out), and anything unparsable is left to RAUC.
func olderThanRunning(offered, running string) bool {
	r, ok := parseSemver(running)
	if !ok || (r.core == [3]uint64{} && r.pre != "") {
		return false
	}
	o, ok := parseSemver(offered)
	return ok && compareSemver(o, r) < 0
}

type semver struct {
	core [3]uint64
	pre  string
}

func parseSemver(v string) (semver, bool) {
	v, _, _ = strings.Cut(v, "+")
	main, pre, _ := strings.Cut(v, "-")
	parts := strings.Split(main, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var s semver
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return semver{}, false
		}
		s.core[i] = n
	}
	s.pre = pre
	return s, true
}

// compareSemver follows semver 2.0.0 precedence: the core numerically, then
// a release above any of its pre-releases, then pre-release identifiers
// (numbers numerically, below words; words as text).
func compareSemver(a, b semver) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			if a.core[i] < b.core[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case a.pre == b.pre:
		return 0
	case a.pre == "":
		return 1
	case b.pre == "":
		return -1
	}
	as, bs := strings.Split(a.pre, "."), strings.Split(b.pre, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := compareIdentifier(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return compareInt(len(as), len(bs))
}

func compareIdentifier(a, b string) int {
	an, aErr := strconv.ParseUint(a, 10, 64)
	bn, bErr := strconv.ParseUint(b, 10, 64)
	switch {
	case aErr == nil && bErr == nil:
		if an == bn {
			return 0
		}
		if an < bn {
			return -1
		}
		return 1
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
