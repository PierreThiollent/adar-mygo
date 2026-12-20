package shared

import (
	"cmp"
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What an agent in a terminal has set for later: a reminder for a time ("tomorrow morning, look at the build") or a
// task that repeats (Claude Code: CronCreate, ScheduleWakeup, /loop). Such a task lives in the agent's own process:
// it runs in the same conversation when its time comes, and only while that terminal is still open. Claude Code says
// what its session has pending each time a turn ends (its Stop hook is handed session_crons), which is how Adar hears
// of them, marks the terminal and asks before closing it or quitting.

// ReminderSeen is a reminder as the agent names it.
type ReminderSeen struct {
	ID string `json:"id"`
	// Schedule is when: a cron expression in local time (minute hour day month weekday); "" when Adar cannot read it.
	Schedule string `json:"schedule"`
	// Recurring is true when it runs again at every match; false for a single time.
	Recurring bool `json:"recurring"`
}

// TerminalReminder is a reminder of a terminal's agent, with when Adar first heard of it.
type TerminalReminder struct {
	ReminderSeen
	// Since is when Adar first heard of it (ms): a single time is the first match after this, and stays that one
	// once it passed.
	Since int64 `json:"since"`
}

// MaxReminders is more than an agent's session holds (Claude Code keeps at most 50).
const MaxReminders = 64

// remindersCron is a five-field cron expression, read (the TS private Cron).
type remindersCron struct {
	minutes  []int
	hours    []int
	days     map[int]bool
	months   map[int]bool
	weekdays map[int]bool
	// either is true when a day of the month and a day of the week are both named: either one is enough, as cron has
	// always read it.
	either bool
}

// remindersCronFields is the range of each field of a cron expression: minute, hour, day, month, weekday (Sunday is
// 0 and 7). The TS tuples [min, max] as [2]int.
var remindersCronFields = [5][2]int{
	{0, 59},
	{0, 23},
	{1, 31},
	{1, 12},
	{0, 7},
}

// remindersMaxDays is how far a cron expression is looked for: a 29th of February can be eight years away.
const remindersMaxDays = 366*8 + 2

// ResumeCommand is how what was set for later is had back: Claude Code restores it with the session (a single time,
// only before it passed).
const ResumeCommand = "claude --resume"

// ResumeHint says the same for where each terminal has its own line (quitting): one sentence after them all.
const ResumeHint = "What an agent set for later comes back when its session is resumed in time (" + ResumeCommand + ")."

// ParseReminders reads the reminders in what a hook passes on: a JSON list of { id, schedule, recurring } and
// whatever followed it on its line (the rest of the hook's input). A list cut short gives the reminders that were
// whole; ok is false when there is no list to read, which changes nothing.
func ParseReminders(line string) (reminders []ReminderSeen, ok bool) {
	if !strings.HasPrefix(line, "[") {
		return nil, false
	}
	out := []ReminderSeen{}
	depth, start := 0, -1
	quoted := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quoted {
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '[', '{':
			if c == '{' && depth == 1 {
				start = i
			}
			depth++
		case ']', '}':
			depth--
			if c == '}' && depth == 1 && start >= 0 {
				if r := obj(json.RawMessage(line[start : i+1])); r != nil {
					schedule := strings.Join(strings.Fields(reminderField(r.s("schedule"), 100)), " ")
					id := cmp.Or(reminderField(r.s("id"), 64), schedule)
					if _, valid := parseCron(schedule); !valid {
						schedule = ""
					}
					out = append(out, ReminderSeen{ID: id, Schedule: schedule, Recurring: r.b("recurring")})
					if len(out) == MaxReminders {
						return out, true
					}
				}
				start = -1
			}
			if depth <= 0 {
				return out, true
			}
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

var cronPart = regexp.MustCompile(`^(?:\*|(\d{1,2})(?:-(\d{1,2}))?)(?:/(\d{1,3}))?$`)
var controlText = regexp.MustCompile("[\x00-\x1f\x7f-\u009f]")

// reminderField removes controls before displaying metadata from a hook.
func reminderField(s string, n int) string {
	return shortText(strings.TrimSpace(controlText.ReplaceAllString(s, " ")), n)
}

// parseCron validates all five fields before looking for a matching date.
func parseCron(schedule string) (remindersCron, bool) {
	f := strings.Fields(schedule)
	if len(f) != 5 {
		return remindersCron{}, false
	}
	var sets [5]map[int]bool
	for i, field := range f {
		lo, hi := remindersCronFields[i][0], remindersCronFields[i][1]
		set := map[int]bool{}
		for part := range strings.SplitSeq(field, ",") {
			m := cronPart.FindStringSubmatch(part)
			if m == nil {
				return remindersCron{}, false
			}
			from, to, step := lo, hi, 1
			if m[1] != "" {
				from, _ = strconv.Atoi(m[1])
				if m[2] != "" {
					to, _ = strconv.Atoi(m[2])
				} else if m[3] == "" {
					to = from
				}
			}
			if m[3] != "" {
				step, _ = strconv.Atoi(m[3])
			}
			if step < 1 || from < lo || to > hi || from > to {
				return remindersCron{}, false
			}
			for v := from; v <= to; v += step {
				set[v] = true
			}
		}
		sets[i] = set
	}
	// Cron uses OR when both the day of month and weekday are restricted.
	c := remindersCron{days: sets[2], months: sets[3], weekdays: sets[4], either: f[2][0] != '*' && f[4][0] != '*'}
	if c.weekdays[7] {
		c.weekdays[0] = true
	}
	for m := range 60 {
		if sets[0][m] {
			c.minutes = append(c.minutes, m)
		}
	}
	for h := range 24 {
		if sets[1][h] {
			c.hours = append(c.hours, h)
		}
	}
	return c, true
}

// Prefer the next future task, falling back to the most recent overdue one.
func nextReminder(list []TerminalReminder, now time.Time, locale string) (string, bool) {
	var future, past time.Time
	for _, r := range list {
		at, ok := ReminderTime(r, now)
		if !ok {
			continue
		}
		if at.After(now) {
			if future.IsZero() || at.Before(future) {
				future = at
			}
		} else if past.IsZero() || at.After(past) {
			past = at
		}
	}
	if !future.IsZero() {
		return WhenText(future, now, locale), true
	}
	if !past.IsZero() {
		return WhenText(past, now, locale), false
	}
	return "", false
}

// reminderSentence capitalises the first word of the English reminder label.
func reminderSentence(list []TerminalReminder, now time.Time, locale string) string {
	s := RemindersText(list, now, locale)
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// localMinute matches the calendar behaviour of JavaScript Date: use the
// earlier occurrence of a repeated minute and advance through a skipped one.
func localMinute(day time.Time, hour, minute int) time.Time {
	y, m, d := day.Date()
	loc := day.Location()
	wall := time.Date(y, m, d, hour, minute, 0, 0, time.UTC)
	_, offset := day.Zone()
	first := wall.Add(-time.Duration(offset) * time.Second).In(loc)
	_, actual := first.Zone()
	if actual == offset {
		return first
	}
	second := wall.Add(-time.Duration(actual) * time.Second).In(loc)
	if _, resolved := second.Zone(); resolved == actual {
		return second
	}
	return first
}

// NextCronTime returns the first time after after that a five-field cron expression names, in this machine's time
// (after's location); ok is false when it is no cron expression, or names no day that exists (the 31st of
// February).
func NextCronTime(schedule string, after time.Time) (next time.Time, ok bool) {
	c, ok := parseCron(schedule)
	if !ok {
		return time.Time{}, false
	}
	first := localMinute(after, after.Hour(), after.Minute()+1)
	y, m, d := first.Date()
	loc := after.Location()
	for i := 0; i < remindersMaxDays; i++ {
		day := time.Date(y, m, d+i, 0, 0, 0, 0, loc)
		if !c.months[int(day.Month())] {
			continue
		}
		dom, dow := c.days[day.Day()], c.weekdays[int(day.Weekday())]
		if c.either && !dom && !dow || !c.either && (!dom || !dow) {
			continue
		}
		for _, h := range c.hours {
			for _, minute := range c.minutes {
				if i == 0 && (h < first.Hour() || h == first.Hour() && minute < first.Minute()) {
					continue
				}
				t := localMinute(day, h, minute)
				if t.After(after) {
					return t, true
				}
			}
		}
	}
	return time.Time{}, false
}

// ReminderTime returns when a reminder comes due: its one time (which may be past: it is overdue, and the agent runs
// it once it can), or the next time of one that repeats; ok is false when its expression could not be read.
func ReminderTime(r TerminalReminder, now time.Time) (at time.Time, ok bool) {
	after := now
	if !r.Recurring {
		after = time.UnixMilli(r.Since).In(now.Location())
	}
	return NextCronTime(r.Schedule, after)
}

// WhenText returns a time in words, for the middle of a sentence: "today at 18:33", "tomorrow at 9:00", "on Wed,
// Dec 2 at 9:00". The hour is written as the system writes it, or as locale does ("en-GB", "en-US": tests); ""
// for the system's.
func WhenText(at, now time.Time, locale string) string {
	at = at.In(now.Location())
	clock := strconv.Itoa(at.Hour()) + at.Format(":04")
	if locale == "" {
		locale = cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_TIME"), os.Getenv("LANG"))
	}
	locale, _, _ = strings.Cut(locale, ".")
	switch strings.ToLower(strings.ReplaceAll(locale, "_", "-")) {
	case "en-us", "en-ca", "en-au", "en-nz", "en-in", "en-ph", "en":
		clock = at.Format("3:04 PM")
	}
	midnight := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	days := math.Round(midnight(at).Sub(midnight(now)).Hours() / 24)
	switch days {
	case 0:
		return "today at " + clock
	case 1:
		return "tomorrow at " + clock
	case -1:
		return "yesterday at " + clock
	}
	layout := "Mon, Jan 2"
	if math.Abs(days) > 300 {
		layout += ", 2006"
	}
	return "on " + at.Format(layout) + " at " + clock
}

// RemindersText returns what an agent has set for later, as the start of a sentence would name it: "a reminder for
// tomorrow at 9:00", "a repeating task (next: today at 18:35)", "3 scheduled tasks (next: tomorrow at 9:00)"; ""
// for none.
func RemindersText(list []TerminalReminder, now time.Time, locale string) string {
	if len(list) == 0 {
		return ""
	}
	when, ahead := nextReminder(list, now, locale)
	if len(list) > 1 {
		s := strconv.Itoa(len(list)) + " scheduled tasks"
		if when == "" {
			return s
		}
		if ahead {
			return s + " (next: " + when + ")"
		}
		return s + " (one was due " + when + ")"
	}
	if list[0].Recurring {
		if when == "" {
			return "a repeating task"
		}
		return "a repeating task (next: " + when + ")"
	}
	if when == "" {
		return "a reminder"
	}
	if ahead {
		return "a reminder for " + when
	}
	return "a reminder that was due " + when
}

// RemindersShort says the same in the few words a terminal's header has room for: "tomorrow at 9:00",
// "3 · tomorrow at 9:00", "due today at 18:33".
func RemindersShort(list []TerminalReminder, now time.Time, locale string) string {
	if len(list) == 0 {
		return ""
	}
	when, ahead := nextReminder(list, now, locale)
	if when == "" {
		if len(list) > 1 {
			return strconv.Itoa(len(list)) + " scheduled"
		}
		if list[0].Recurring {
			return "repeating task"
		}
		return "reminder"
	}
	if !ahead {
		when = "due " + when
	}
	if len(list) > 1 {
		return strconv.Itoa(len(list)) + " · " + when
	}
	return when
}

// ReminderTitle returns what the mark on a terminal says: "A reminder for tomorrow at 9:00, set by Claude Code. It
// only runs while this terminal stays open."
func ReminderTitle(list []TerminalReminder, who string, now time.Time, locale string) string {
	if len(list) == 0 {
		return ""
	}
	subject := "It only runs"
	if len(list) > 1 {
		subject = "They only run"
	}
	return reminderSentence(list, now, locale) + ", set by " + cmp.Or(who, "an agent") + ". " + subject + " while this terminal stays open."
}

// LostReminders returns what closing terminals would lose besides the programs in them, as a sentence: "A reminder
// for tomorrow at 9:00 will be lost with it, unless that session is resumed before then (claude --resume)."; ""
// when none of them has anything set for later. Only each terminal's Reminders is read.
func LostReminders(terminals []TerminalInfo, now time.Time, locale string) string {
	var all []TerminalReminder
	waiting := 0
	for _, t := range terminals {
		if len(t.Reminders) > 0 {
			waiting++
			all = append(all, t.Reminders...)
		}
	}
	if waiting == 0 {
		return ""
	}
	resumed := "those sessions are resumed"
	if waiting == 1 {
		resumed = "that session is resumed"
		if len(all) == 1 && !all[0].Recurring {
			resumed += " before then"
		}
	}
	return reminderSentence(all, now, locale) + " will be lost with it, unless " + resumed + " (" + ResumeCommand + ")."
}

// ReminderLines says the same for quitting, a line for each terminal that has something set for later: "A reminder
// for tomorrow at 9:00, set by Claude Code in landing" (where names the place a terminal's owner is in).
func ReminderLines(terminals []TerminalInfo, where func(owner string) string, now time.Time, locale string) []string {
	lines := []string{}
	for _, t := range terminals {
		if len(t.Reminders) > 0 {
			lines = append(lines, reminderSentence(t.Reminders, now, locale)+", set by "+cmp.Or(t.Name, "an agent")+" in "+where(t.Owner))
		}
	}
	return lines
}
