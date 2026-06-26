package monitors

import (
	"testing"
	"time"
)

func mustParse(t *testing.T, kind, value, unit string) Schedule {
	t.Helper()
	s, err := ParseSchedule(kind, value, unit, "UTC")
	if err != nil {
		t.Fatalf("ParseSchedule(%q,%q,%q): %v", kind, value, unit, err)
	}
	return s
}

func TestCrontabNext(t *testing.T) {
	utc := time.UTC
	at := func(y int, mo time.Month, d, h, mi int) time.Time {
		return time.Date(y, mo, d, h, mi, 0, 0, utc)
	}
	cases := []struct {
		name string
		expr string
		from time.Time
		want time.Time
	}{
		{"hourly", "0 * * * *", at(2026, 1, 1, 10, 30), at(2026, 1, 1, 11, 0)},
		{"every 15m step", "*/15 * * * *", at(2026, 1, 1, 10, 7), at(2026, 1, 1, 10, 15)},
		{"strictly after exact", "0 * * * *", at(2026, 1, 1, 11, 0), at(2026, 1, 1, 12, 0)},
		{"weekday 9:30 from Sat", "30 9 * * 1-5", at(2026, 1, 3, 10, 0), at(2026, 1, 5, 9, 30)},
		{"weekday 9:30 same day", "30 9 * * 1-5", at(2026, 1, 2, 9, 0), at(2026, 1, 2, 9, 30)},
		{"weekday 9:30 rolls to Mon", "30 9 * * 1-5", at(2026, 1, 2, 9, 45), at(2026, 1, 5, 9, 30)},
		{"yearly Jan 1", "0 0 1 1 *", at(2026, 6, 1, 12, 0), at(2027, 1, 1, 0, 0)},
		{"list of minutes", "0,30 * * * *", at(2026, 1, 1, 10, 5), at(2026, 1, 1, 10, 30)},
		{"day-of-month", "0 0 15 * *", at(2026, 1, 1, 0, 0), at(2026, 1, 15, 0, 0)},
	}
	for _, c := range cases {
		s := mustParse(t, "crontab", c.expr, "")
		got, err := s.Next(c.from)
		if err != nil {
			t.Fatalf("%s: Next: %v", c.name, err)
		}
		if !got.Equal(c.want) {
			t.Errorf("%s: Next(%s) = %s, want %s", c.name, c.from.Format(time.RFC3339), got.Format(time.RFC3339), c.want.Format(time.RFC3339))
		}
	}
}

func TestIntervalNext(t *testing.T) {
	from := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		value, unit string
		want        time.Duration
	}{
		{"5", "minute", 5 * time.Minute},
		{"2", "hour", 2 * time.Hour},
		{"1", "day", 24 * time.Hour},
		{"1", "week", 7 * 24 * time.Hour},
	}
	for _, c := range cases {
		s := mustParse(t, "interval", c.value, c.unit)
		got, err := s.Next(from)
		if err != nil {
			t.Fatalf("interval %s %s: %v", c.value, c.unit, err)
		}
		if !got.Equal(from.Add(c.want)) {
			t.Errorf("interval %s %s: got %s, want %s", c.value, c.unit, got, from.Add(c.want))
		}
	}
}

func TestScheduleParseErrors(t *testing.T) {
	bad := []struct{ kind, value, unit string }{
		{"crontab", "* * * *", ""},        // 4 fields
		{"crontab", "60 * * * *", ""},     // minute out of range
		{"crontab", "0 0 0 1 *", ""},      // day-of-month 0 invalid
		{"crontab", "x * * * *", ""},      // non-numeric
		{"interval", "0", "minute"},       // zero count
		{"interval", "5", "fortnight"},    // bad unit
		{"nonsense", "", ""},              // unknown kind
	}
	for _, b := range bad {
		if _, err := ParseSchedule(b.kind, b.value, b.unit, "UTC"); err == nil {
			t.Errorf("ParseSchedule(%q,%q,%q) = nil error, want error", b.kind, b.value, b.unit)
		}
	}
}
