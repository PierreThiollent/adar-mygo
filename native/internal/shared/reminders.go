package shared

import "time"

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
	// not ported
	return nil, false
}

// NextCronTime returns the first time after after that a five-field cron expression names, in this machine's time
// (after's location); ok is false when it is no cron expression, or names no day that exists (the 31st of
// February).
func NextCronTime(schedule string, after time.Time) (next time.Time, ok bool) {
	// not ported
	return time.Time{}, false
}

// ReminderTime returns when a reminder comes due: its one time (which may be past: it is overdue, and the agent runs
// it once it can), or the next time of one that repeats; ok is false when its expression could not be read.
func ReminderTime(r TerminalReminder, now time.Time) (at time.Time, ok bool) {
	// not ported
	return time.Time{}, false
}

// WhenText returns a time in words, for the middle of a sentence: "today at 18:33", "tomorrow at 9:00", "on Wed,
// Dec 2 at 9:00". The hour is written as the system writes it, or as locale does ("en-GB", "en-US": tests); ""
// for the system's.
func WhenText(at, now time.Time, locale string) string {
	// not ported
	return ""
}

// RemindersText returns what an agent has set for later, as the start of a sentence would name it: "a reminder for
// tomorrow at 9:00", "a repeating task (next: today at 18:35)", "3 scheduled tasks (next: tomorrow at 9:00)"; ""
// for none.
func RemindersText(list []TerminalReminder, now time.Time, locale string) string {
	// not ported
	return ""
}

// RemindersShort says the same in the few words a terminal's header has room for: "tomorrow at 9:00",
// "3 · tomorrow at 9:00", "due today at 18:33".
func RemindersShort(list []TerminalReminder, now time.Time, locale string) string {
	// not ported
	return ""
}

// ReminderTitle returns what the mark on a terminal says: "A reminder for tomorrow at 9:00, set by Claude Code. It
// only runs while this terminal stays open."
func ReminderTitle(list []TerminalReminder, who string, now time.Time, locale string) string {
	// not ported
	return ""
}

// LostReminders returns what closing terminals would lose besides the programs in them, as a sentence: "A reminder
// for tomorrow at 9:00 will be lost with it, unless that session is resumed before then (claude --resume)."; ""
// when none of them has anything set for later. Only each terminal's Reminders is read.
func LostReminders(terminals []TerminalInfo, now time.Time, locale string) string {
	// not ported
	return ""
}

// ReminderLines says the same for quitting, a line for each terminal that has something set for later: "A reminder
// for tomorrow at 9:00, set by Claude Code in landing" (where names the place a terminal's owner is in).
func ReminderLines(terminals []TerminalInfo, where func(owner string) string, now time.Time, locale string) []string {
	// not ported
	return nil
}
