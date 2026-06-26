package monitors

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is a monitor's expected cadence: either a 5-field crontab expression
// or a fixed interval. Next reports the next expected fire time.
type Schedule struct {
	Kind     string // "crontab" | "interval"
	Interval time.Duration
	cron     *cronSpec
	loc      *time.Location
}

// cronSpec holds the allowed-value sets for each of the five crontab fields.
type cronSpec struct {
	min   [60]bool
	hour  [24]bool
	dom   [32]bool // 1..31
	month [13]bool // 1..12
	dow   [7]bool  // 0=Sunday..6=Saturday
	// Vixie semantics: when both day-of-month and day-of-week are restricted, a
	// day matches if EITHER matches; when one is "*", only the other applies.
	domStar bool
	dowStar bool
}

// ParseSchedule builds a Schedule. For "crontab", value is the expression
// ("0 * * * *"). For "interval", value is the count and unit one of
// minute|hour|day|week. tz is the monitor timezone (defaults to UTC).
func ParseSchedule(kind, value, unit, tz string) (Schedule, error) {
	loc := time.UTC
	if tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	switch kind {
	case "interval":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n <= 0 {
			return Schedule{}, fmt.Errorf("invalid interval count %q", value)
		}
		var per time.Duration
		switch unit {
		case "minute", "minutes":
			per = time.Minute
		case "hour", "hours":
			per = time.Hour
		case "day", "days":
			per = 24 * time.Hour
		case "week", "weeks":
			per = 7 * 24 * time.Hour
		default:
			return Schedule{}, fmt.Errorf("invalid interval unit %q", unit)
		}
		return Schedule{Kind: "interval", Interval: time.Duration(n) * per, loc: loc}, nil
	case "crontab":
		spec, err := parseCron(value)
		if err != nil {
			return Schedule{}, err
		}
		return Schedule{Kind: "crontab", cron: spec, loc: loc}, nil
	default:
		return Schedule{}, fmt.Errorf("unknown schedule type %q", kind)
	}
}

// Next returns the next expected fire time strictly after `from`.
func (s Schedule) Next(from time.Time) (time.Time, error) {
	switch s.Kind {
	case "interval":
		return from.Add(s.Interval), nil
	case "crontab":
		return s.cron.next(from.In(s.loc))
	default:
		return time.Time{}, fmt.Errorf("uninitialized schedule")
	}
}

func parseCron(expr string) (*cronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("crontab must have 5 fields, got %d in %q", len(fields), expr)
	}
	s := &cronSpec{}
	if err := parseField(fields[0], 0, 59, s.min[:]); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if err := parseField(fields[1], 0, 23, s.hour[:]); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if err := parseField(fields[2], 1, 31, s.dom[:]); err != nil {
		return nil, fmt.Errorf("day-of-month: %w", err)
	}
	if err := parseField(fields[3], 1, 12, s.month[:]); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	// day-of-week: accept 0-7 (0 and 7 both Sunday), fold into 0..6.
	dow7 := make([]bool, 8)
	if err := parseField(fields[4], 0, 7, dow7); err != nil {
		return nil, fmt.Errorf("day-of-week: %w", err)
	}
	for i := 0; i <= 7; i++ {
		if dow7[i] {
			s.dow[i%7] = true
		}
	}
	s.domStar = fields[2] == "*"
	s.dowStar = fields[4] == "*"
	return s, nil
}

// parseField fills `set[min..max]` from one crontab field (supports *, lists,
// ranges, and steps: "*", "5", "1,2,3", "1-5", "*/15", "0-30/10").
func parseField(field string, min, max int, set []bool) error {
	for _, part := range strings.Split(field, ",") {
		step := 1
		rng := part
		if i := strings.IndexByte(part, '/'); i >= 0 {
			s, err := strconv.Atoi(part[i+1:])
			if err != nil || s <= 0 {
				return fmt.Errorf("bad step %q", part)
			}
			step = s
			rng = part[:i]
		}
		lo, hi := min, max
		if rng != "*" {
			if i := strings.IndexByte(rng, '-'); i >= 0 {
				a, err1 := strconv.Atoi(rng[:i])
				b, err2 := strconv.Atoi(rng[i+1:])
				if err1 != nil || err2 != nil {
					return fmt.Errorf("bad range %q", rng)
				}
				lo, hi = a, b
			} else {
				v, err := strconv.Atoi(rng)
				if err != nil {
					return fmt.Errorf("bad value %q", rng)
				}
				lo, hi = v, v
			}
		}
		if lo < min || hi > max || lo > hi {
			return fmt.Errorf("value out of range [%d,%d]: %q", min, max, part)
		}
		for v := lo; v <= hi; v += step {
			set[v] = true
		}
	}
	return nil
}

// next computes the next matching minute strictly after `from` (already in the
// schedule's location). Bounded to ~5 years to guarantee termination on
// impossible specs (e.g. Feb 30).
func (c *cronSpec) next(from time.Time) (time.Time, error) {
	// Start at the next whole minute.
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		if !c.month[int(t.Month())] {
			// Jump to the first day of the next month.
			t = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, 1, 0)
			continue
		}
		if !c.dayMatch(t) {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).AddDate(0, 0, 1)
			continue
		}
		if !c.hour[t.Hour()] {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location()).Add(time.Hour)
			continue
		}
		if !c.min[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("no matching time within 5 years")
}

func (c *cronSpec) dayMatch(t time.Time) bool {
	domOK := c.dom[t.Day()]
	dowOK := c.dow[int(t.Weekday())]
	switch {
	case c.domStar && c.dowStar:
		return true
	case c.domStar:
		return dowOK
	case c.dowStar:
		return domOK
	default:
		return domOK || dowOK // Vixie: either restricted field matches
	}
}
