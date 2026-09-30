package ota

import (
	"strconv"
	"strings"
	"time"
)

// windowAt reports whether now falls inside the daily window start–end
// (HH:MM, in loc; one that ends before it starts runs past midnight), and
// when the window next opens when it does not.
func windowAt(start, end string, now time.Time, loc *time.Location) (next time.Time, inside bool) {
	s, okS := minutes(start)
	e, okE := minutes(end)
	if !okS || !okE || s == e {
		return time.Time{}, true // no usable window: any time
	}
	local := now.In(loc)
	cur := local.Hour()*60 + local.Minute()
	if s < e {
		inside = cur >= s && cur < e
	} else {
		inside = cur >= s || cur < e
	}
	if inside {
		return time.Time{}, true
	}
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	next = day.Add(time.Duration(s) * time.Minute)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next, false
}

func minutes(hhmm string) (int, bool) {
	h, m, ok := strings.Cut(hhmm, ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, false
	}
	return hh*60 + mm, true
}
