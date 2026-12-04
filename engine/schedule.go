package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is when a job runs, as a five-field cron expression evaluated in
// UTC. Spec is what the config said.
type Schedule struct {
	Spec string
	Cron string

	minute, hour, dom, month, dow uint64
	domAny, dowAny                bool
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// ParseSchedule reads "hourly", "daily HH:MM", "weekly <weekday> HH:MM" or a
// five-field cron expression.
func ParseSchedule(spec string) (Schedule, error) {
	f := strings.Fields(spec)
	var cron string
	switch {
	case len(f) == 1 && f[0] == "hourly":
		cron = "0 * * * *"
	case len(f) == 2 && f[0] == "daily":
		h, m, err := clock(f[1])
		if err != nil {
			return Schedule{}, err
		}
		cron = fmt.Sprintf("%d %d * * *", m, h)
	case len(f) == 3 && f[0] == "weekly":
		day := -1
		for i, w := range weekdays {
			if w == f[1] {
				day = i
			}
		}
		if day < 0 {
			return Schedule{}, fmt.Errorf("%q is not a weekday: use monday to sunday", f[1])
		}
		h, m, err := clock(f[2])
		if err != nil {
			return Schedule{}, err
		}
		cron = fmt.Sprintf("%d %d * * %d", m, h, day)
	case len(f) == 5:
		cron = strings.Join(f, " ")
	default:
		return Schedule{}, fmt.Errorf(`h.schedule: %q is not a schedule: use "hourly", "daily HH:MM", "weekly <weekday> HH:MM" or a five-field cron expression`, spec)
	}
	s := Schedule{Spec: spec, Cron: cron}
	parts := strings.Fields(cron)
	var err error
	if s.minute, _, err = cronField(parts[0], 0, 59); err != nil {
		return Schedule{}, fmt.Errorf("h.schedule: minute: %w", err)
	}
	if s.hour, _, err = cronField(parts[1], 0, 23); err != nil {
		return Schedule{}, fmt.Errorf("h.schedule: hour: %w", err)
	}
	if s.dom, s.domAny, err = cronField(parts[2], 1, 31); err != nil {
		return Schedule{}, fmt.Errorf("h.schedule: day of month: %w", err)
	}
	if s.month, _, err = cronField(parts[3], 1, 12); err != nil {
		return Schedule{}, fmt.Errorf("h.schedule: month: %w", err)
	}
	if s.dow, s.dowAny, err = cronField(parts[4], 0, 7); err != nil {
		return Schedule{}, fmt.Errorf("h.schedule: day of week: %w", err)
	}
	if s.dow&(1<<7) != 0 {
		s.dow |= 1 // 7 is Sunday too
	}
	return s, nil
}

func clock(s string) (int, int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, fmt.Errorf("%q is not a time of day: use HH:MM, such as 09:30", s)
	}
	return t.Hour(), t.Minute(), nil
}

func cronField(s string, lo, hi int) (bits uint64, any bool, err error) {
	for _, part := range strings.Split(s, ",") {
		rng, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			if step, err = strconv.Atoi(stepStr); err != nil || step < 1 {
				return 0, false, fmt.Errorf("bad step in %q", part)
			}
		}
		from, to := lo, hi
		switch {
		case rng == "*":
			if !hasStep {
				any = true
			}
		case strings.Contains(rng, "-"):
			a, b, _ := strings.Cut(rng, "-")
			if from, err = strconv.Atoi(a); err != nil {
				return 0, false, fmt.Errorf("bad range %q", part)
			}
			if to, err = strconv.Atoi(b); err != nil {
				return 0, false, fmt.Errorf("bad range %q", part)
			}
		default:
			if from, err = strconv.Atoi(rng); err != nil {
				return 0, false, fmt.Errorf("bad value %q", part)
			}
			to = from
			if hasStep {
				to = hi
			}
		}
		if from < lo || to > hi || from > to {
			return 0, false, fmt.Errorf("%q is out of range %d-%d", part, lo, hi)
		}
		for i := from; i <= to; i += step {
			bits |= 1 << i
		}
	}
	return bits, any, nil
}

// Next is the first time after t, to the minute, that the schedule runs.
func (s Schedule) Next(t time.Time) time.Time {
	t = t.UTC().Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		switch {
		case s.month&(1<<int(t.Month())) == 0:
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		case !s.dayMatches(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, time.UTC)
		case s.hour&(1<<t.Hour()) == 0:
			t = t.Truncate(time.Hour).Add(time.Hour)
		case s.minute&(1<<t.Minute()) == 0:
			t = t.Add(time.Minute)
		default:
			return t
		}
	}
	return time.Time{}
}

// Cron's rule: when both day fields are restricted, either may match.
func (s Schedule) dayMatches(t time.Time) bool {
	dom := s.dom&(1<<t.Day()) != 0
	dow := s.dow&(1<<int(t.Weekday())) != 0
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return dow
	case s.dowAny:
		return dom
	}
	return dom || dow
}
