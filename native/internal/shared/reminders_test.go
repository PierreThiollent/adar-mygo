package shared

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// reminderAt is a moment of this machine's own time, so the tests read the same in any time zone.
func reminderAt(y, mo, d, h, mi, s int) time.Time {
	return time.Date(y, time.Month(mo), d, h, mi, s, 0, time.Local)
}

func reminderDay(t time.Time, ok bool) string {
	if !ok {
		return "never"
	}
	return t.Format("2006-01-02 15:04")
}

// Monday 30 November 2026, 18:31:20.
var reminderNow = reminderAt(2026, 11, 30, 18, 31, 20)

func reminderOnce(schedule string, since time.Time, id string) TerminalReminder {
	return TerminalReminder{ReminderSeen: ReminderSeen{ID: id, Schedule: schedule}, Since: since.UnixMilli()}
}

func reminderAgain(schedule string) TerminalReminder {
	return TerminalReminder{ReminderSeen: ReminderSeen{ID: "b2", Schedule: schedule, Recurring: true}, Since: reminderNow.UnixMilli()}
}

func TestTheRemindersAHookPassesOn(t *testing.T) {
	parse := func(t *testing.T, line string, want []ReminderSeen) {
		t.Helper()
		got, ok := ParseReminders(line)
		if !ok || len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("ParseReminders(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}

	t.Run("reads the list, and leaves what follows it on the line", func(t *testing.T) {
		parse(t, `[{"id":"a1b2c3d4","schedule":"33 18 30 11 *","recurring":false,"prompt":""},{"id":"e5f6","schedule":"7 9 * * *","recurring":true,"prompt":""}]}`,
			[]ReminderSeen{{ID: "a1b2c3d4", Schedule: "33 18 30 11 *"}, {ID: "e5f6", Schedule: "7 9 * * *", Recurring: true}})
		parse(t, "[]}", nil)
		// Keys after the list, whatever they hold, are not part of it.
		parse(t, `[{"id":"a","schedule":"0 9 * * *","recurring":true}],"later":[{"id":"z","schedule":"1 1 1 1 *"}]}`,
			[]ReminderSeen{{ID: "a", Schedule: "0 9 * * *", Recurring: true}})
	})

	t.Run("is not thrown by brackets and quotes inside its strings", func(t *testing.T) {
		line := `[{"id":"a","schedule":"0 9 * * *","recurring":false,"prompt":"say \"]}\" and [{ \\"},{"id":"b","schedule":"*/5 * * * *","recurring":true,"prompt":"}"}]}`
		got, _ := ParseReminders(line)
		var ids []string
		for _, r := range got {
			ids = append(ids, r.ID)
		}
		if want := []string{"a", "b"}; !reflect.DeepEqual(ids, want) {
			t.Errorf("ids = %q, want %q", ids, want)
		}
	})

	t.Run("keeps the whole ones of a list cut short, and nothing of what is no list", func(t *testing.T) {
		parse(t, `[{"id":"a","schedule":"0 9 * * *","recurring":false,"prompt":""},{"id":"b","sched`, []ReminderSeen{{ID: "a", Schedule: "0 9 * * *"}})
		for _, bad := range []string{`[{"id":"a","sched`, "", `{"id":"a"}`, "nonsense"} {
			if got, ok := ParseReminders(bad); ok {
				t.Errorf("ParseReminders(%q) = %+v, want refused", bad, got)
			}
		}
	})

	t.Run("counts a reminder whose time it cannot read, without the time", func(t *testing.T) {
		parse(t, `[{"id":"a","schedule":"@daily","recurring":true},{"schedule":"0 9 * * MON"},{"id":7,"schedule":" 5  9 * * * "},"text",[1]]`,
			[]ReminderSeen{{ID: "a", Recurring: true}, {ID: "0 9 * * MON"}, {ID: "5 9 * * *", Schedule: "5 9 * * *"}})
		// What it shows is cleaned, and the list has an end.
		if got, _ := ParseReminders(`[{"id":"a\u0007b\u001b[31m","schedule":"0 9 * * *"}]`); len(got) != 1 || got[0].ID != "a b [31m" {
			t.Errorf("a cleaned id: %+v", got)
		}
		items := make([]string, 80)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":"r%d","schedule":"0 9 * * *"}`, i)
		}
		if got, _ := ParseReminders("[" + strings.Join(items, ",") + "]"); len(got) != MaxReminders {
			t.Errorf("80 reminders read as %d, want %d", len(got), MaxReminders)
		}
	})
}

func TestWhenACronExpressionComesDue(t *testing.T) {
	next := func(t *testing.T, schedule string, after time.Time, want string) {
		t.Helper()
		if got := reminderDay(NextCronTime(schedule, after)); got != want {
			t.Errorf("NextCronTime(%q, %s) = %s, want %s", schedule, after.Format("2006-01-02 15:04:05"), got, want)
		}
	}
	now := reminderNow

	t.Run("finds a single time, this year or the next", func(t *testing.T) {
		next(t, "33 18 30 11 *", now, "2026-11-30 18:33")
		next(t, "0 9 1 12 *", now, "2026-12-01 09:00")
		// Past for this year.
		next(t, "33 18 30 11 *", reminderAt(2026, 11, 30, 18, 33, 5), "2027-11-30 18:33")
		// Never the minute it is asked in.
		next(t, "31 18 30 11 *", now, "2027-11-30 18:31")
		next(t, "32 18 30 11 *", now, "2026-11-30 18:32")
	})

	t.Run("finds the next time of one that repeats", func(t *testing.T) {
		next(t, "*/15 * * * *", now, "2026-11-30 18:45")
		next(t, "*/5 * * * *", reminderAt(2026, 11, 30, 23, 58, 0), "2026-12-01 00:00")
		next(t, "7 9 * * *", now, "2026-12-01 09:07")
		next(t, "0 9,18 * * *", reminderAt(2026, 11, 30, 10, 0, 0), "2026-11-30 18:00")
		next(t, "5/20 * * * *", now, "2026-11-30 18:45")
		next(t, "0-30/10 8-9 * * *", now, "2026-12-01 08:00")
		// Weekdays: Friday evening leads to Monday; Sunday is 0 and 7.
		next(t, "0 9 * * 1-5", reminderAt(2026, 12, 4, 19, 0, 0), "2026-12-07 09:00")
		next(t, "0 9 * * 7", now, "2026-12-06 09:00")
		next(t, "0 9 * * 0", now, "2026-12-06 09:00")
		next(t, "0 0 1 1 *", now, "2027-01-01 00:00")
	})

	t.Run("takes either a day of the month or a day of the week when both are named", func(t *testing.T) {
		// The 13th or a Friday: Friday 4 December comes first.
		next(t, "0 0 13 * 5", now, "2026-12-04 00:00")
		next(t, "0 0 2 * 5", now, "2026-12-02 00:00")
		// Only one of them named: both must hold.
		next(t, "0 0 13 * *", now, "2026-12-13 00:00")
	})

	t.Run("reaches a 29th of February, and names no day that does not exist", func(t *testing.T) {
		next(t, "0 12 29 2 *", now, "2028-02-29 12:00")
		next(t, "0 0 31 2 *", now, "never")
		next(t, "0 0 30 2 *", now, "never")
	})

	// The TS test also refuses NaN for a time: Go's time.Time has none.
	t.Run("reads nothing that is no cron expression", func(t *testing.T) {
		for _, bad := range []string{"", "tomorrow", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8", "* * * *", "* * * * * *", "5-1 * * * *", "*/0 * * * *", "0 9 * * MON", "@daily", "1,,2 * * * *"} {
			next(t, bad, now, "never")
		}
	})

	t.Run("keeps a single reminder at its one time once that passed, and moves one that repeats on", func(t *testing.T) {
		r := reminderOnce("33 18 30 11 *", now, "a1")
		check := func(got time.Time, ok bool, want string) {
			t.Helper()
			if s := reminderDay(got, ok); s != want {
				t.Errorf("got %s, want %s", s, want)
			}
		}
		got, ok := ReminderTime(r, now)
		check(got, ok, "2026-11-30 18:33")
		// Later that evening it is overdue, not next year's.
		got, ok = ReminderTime(r, reminderAt(2026, 11, 30, 21, 0, 0))
		check(got, ok, "2026-11-30 18:33")
		got, ok = ReminderTime(reminderAgain("7 9 * * *"), reminderAt(2026, 12, 1, 12, 0, 0))
		check(got, ok, "2026-12-02 09:07")
		got, ok = ReminderTime(reminderOnce("", now, "a1"), now)
		check(got, ok, "never")
	})
}

func TestRemindersInWords(t *testing.T) {
	const gb = "en-GB"
	now := reminderNow
	once := func(schedule string) TerminalReminder { return reminderOnce(schedule, now, "a1") }
	again := reminderAgain
	evening := reminderAt(2026, 11, 30, 21, 0, 0)
	list := func(r ...TerminalReminder) []TerminalReminder { return r }
	say := func(t *testing.T, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	t.Run("says a time as a sentence would", func(t *testing.T) {
		say(t, WhenText(reminderAt(2026, 11, 30, 18, 33, 0), now, gb), "today at 18:33")
		say(t, WhenText(reminderAt(2026, 12, 1, 9, 0, 0), now, gb), "tomorrow at 9:00")
		say(t, WhenText(reminderAt(2026, 11, 29, 9, 0, 0), now, gb), "yesterday at 9:00")
		say(t, WhenText(reminderAt(2026, 12, 2, 9, 0, 0), now, gb), "on Wed, Dec 2 at 9:00")
		say(t, WhenText(reminderAt(2027, 11, 30, 18, 33, 0), now, gb), "on Tue, Nov 30, 2027 at 18:33")
		// The hour as the system writes it.
		if got := WhenText(reminderAt(2026, 12, 1, 9, 0, 0), now, "en-US"); !regexp.MustCompile(`^tomorrow at 9:00\sAM$`).MatchString(got) {
			t.Errorf("en-US: got %q, want tomorrow at 9:00 AM", got)
		}
		// Just after midnight, an hour ago was yesterday.
		say(t, WhenText(reminderAt(2026, 11, 30, 23, 50, 0), reminderAt(2026, 12, 1, 0, 10, 0), gb), "yesterday at 23:50")
	})

	t.Run("names what a terminal has set for later", func(t *testing.T) {
		say(t, RemindersText(nil, now, gb), "")
		say(t, RemindersText(list(once("0 9 1 12 *")), now, gb), "a reminder for tomorrow at 9:00")
		say(t, RemindersText(list(again("*/5 * * * *")), now, gb), "a repeating task (next: today at 18:35)")
		say(t, RemindersText(list(once("0 9 1 12 *"), again("*/5 * * * *"), reminderOnce("0 9 2 12 *", now, "c3")), now, gb), "3 scheduled tasks (next: today at 18:35)")
		// Its time passed and it is still there: overdue.
		say(t, RemindersText(list(once("33 18 30 11 *")), evening, gb), "a reminder that was due today at 18:33")
		say(t, RemindersText(list(once("33 18 30 11 *"), reminderOnce("40 18 30 11 *", now, "c3")), evening, gb), "2 scheduled tasks (one was due today at 18:40)")
		// A time Adar could not read.
		say(t, RemindersText(list(once("")), now, gb), "a reminder")
		x := again("")
		x.ID = "x"
		say(t, RemindersText(list(x), now, gb), "a repeating task")
		say(t, RemindersText(list(once(""), again("")), now, gb), "2 scheduled tasks")
	})

	t.Run("says it in the few words a header has room for", func(t *testing.T) {
		say(t, RemindersShort(nil, now, gb), "")
		say(t, RemindersShort(list(once("0 9 1 12 *")), now, gb), "tomorrow at 9:00")
		say(t, RemindersShort(list(once("0 9 1 12 *"), again("*/5 * * * *")), now, gb), "2 · today at 18:35")
		say(t, RemindersShort(list(once("33 18 30 11 *")), evening, gb), "due today at 18:33")
		say(t, RemindersShort(list(once("")), now, gb), "reminder")
		say(t, RemindersShort(list(again("")), now, gb), "repeating task")
		say(t, RemindersShort(list(once(""), again("")), now, gb), "2 scheduled")
	})

	t.Run("says what closing terminals or quitting would lose", func(t *testing.T) {
		claude := TerminalInfo{Name: "Claude Code", Owner: "/p/landing", Reminders: list(once("0 9 1 12 *"))}
		loop := TerminalInfo{Owner: "group:g1", Reminders: list(again("*/5 * * * *"))}
		shell := TerminalInfo{Owner: "/p/landing"}
		say(t, LostReminders([]TerminalInfo{shell}, now, gb), "")
		// A single time comes back only with a session resumed before it; one that repeats, whenever that is.
		say(t, LostReminders([]TerminalInfo{claude, shell}, now, gb), "A reminder for tomorrow at 9:00 will be lost with it, unless that session is resumed before then (claude --resume).")
		say(t, LostReminders([]TerminalInfo{loop}, now, gb), "A repeating task (next: today at 18:35) will be lost with it, unless that session is resumed (claude --resume).")
		both := TerminalInfo{Reminders: append(list(claude.Reminders...), loop.Reminders...)}
		say(t, LostReminders([]TerminalInfo{both}, now, gb), "2 scheduled tasks (next: today at 18:35) will be lost with it, unless that session is resumed (claude --resume).")
		say(t, LostReminders([]TerminalInfo{claude, loop}, now, gb), "2 scheduled tasks (next: today at 18:35) will be lost with it, unless those sessions are resumed (claude --resume).")
		where := func(owner string) string {
			if strings.HasPrefix(owner, "group:") {
				return "Basoa · group"
			}
			return "landing"
		}
		got := ReminderLines([]TerminalInfo{claude, shell, loop}, where, now, gb)
		want := []string{
			"A reminder for tomorrow at 9:00, set by Claude Code in landing",
			"A repeating task (next: today at 18:35), set by an agent in Basoa · group",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ReminderLines = %q, want %q", got, want)
		}
	})
}
