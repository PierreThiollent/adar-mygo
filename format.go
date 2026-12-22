package main

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
)

// summarizeList joins up to max items and counts the rest.
func summarizeList(items []string, max int) string {
	switch n := len(items); {
	case n <= 1:
		return strings.Join(items, "")
	case n <= max:
		return strings.Join(items[:n-1], ", ") + " and " + items[n-1]
	}
	return strings.Join(items[:max], ", ") + " and " + strconv.Itoa(len(items)-max) + " more"
}

// dateLocale is the locale dates are written in: the user's language with their regional formats, as Electron's
// Intl writes them by default (main sets it at launch; English in the tests).
var dateLocale = "en"

// relativeUnits are the units relativeTime picks from, the largest first.
var relativeUnits = []struct {
	unit i18n.RelativeTimeUnit
	secs int64
}{
	{i18n.RelativeYear, 31536000},
	{i18n.RelativeMonth, 2592000},
	{i18n.RelativeWeek, 604800},
	{i18n.RelativeDay, 86400},
	{i18n.RelativeHour, 3600},
	{i18n.RelativeMinute, 60},
}

// relativeTime is how long ago (or in how long) ts was, as Intl.RelativeTimeFormat words it in dateLocale with
// numeric "auto": "5 minutes ago", "yesterday", "il y a 4 minutes"; "just now" under 45 seconds, as Adar says it.
func relativeTime(ts, now int64) string {
	return relativeTimeIn(dateLocale, ts, now)
}

func relativeTimeIn(locale string, ts, now int64) string {
	diff := ts - now
	if diff > -45 && diff < 45 {
		return "just now"
	}
	for _, u := range relativeUnits {
		if diff > -u.secs && diff < u.secs && u.unit != i18n.RelativeMinute {
			continue
		}
		// JavaScript's Math.round: halves go up.
		v := math.Floor(float64(diff)/float64(u.secs) + 0.5)
		return i18n.FormatRelativeTime(locale, v, u.unit, i18n.RelativeTimeOptions{Auto: true})
	}
	return ""
}

// absoluteTime is ts as toLocaleString writes it with a short month and the time: "Oct 19, 2026, 11:24 AM",
// "19 oct. 2026, 11:24".
func absoluteTime(ts int64) string {
	return i18n.FormatDate(dateLocale, time.Unix(ts, 0), i18n.DateOptions{Skeleton: "yMMMdjjmm"})
}
