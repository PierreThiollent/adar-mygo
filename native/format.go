package main

import (
	"math"
	"strconv"
	"strings"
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

// relativeTime is how long ago (or in how long) ts was, in English as Intl.RelativeTimeFormat words it with
// numeric "auto": "just now", "5 minutes ago", "yesterday", "last year", "in 2 days".
func relativeTime(ts, now int64) string {
	diff := ts - now
	abs := diff
	if abs < 0 {
		abs = -abs
	}
	if abs < 45 {
		return "just now"
	}
	units := []struct {
		name       string
		secs       int64
		prev, next string
	}{
		{"year", 31536000, "last year", "next year"},
		{"month", 2592000, "last month", "next month"},
		{"week", 604800, "last week", "next week"},
		{"day", 86400, "yesterday", "tomorrow"},
		{"hour", 3600, "", ""},
		{"minute", 60, "", ""},
	}
	for _, u := range units {
		if abs < u.secs && u.name != "minute" {
			continue
		}
		v := int64(math.Round(float64(diff) / float64(u.secs)))
		switch {
		case v == -1 && u.prev != "":
			return u.prev
		case v == 1 && u.next != "":
			return u.next
		case v == 0:
			return "this " + u.name
		}
		n := v
		if n < 0 {
			n = -n
		}
		words := strconv.FormatInt(n, 10) + " " + u.name
		if n != 1 {
			words += "s"
		}
		if v < 0 {
			return words + " ago"
		}
		return "in " + words
	}
	return ""
}
