package engine_test

import (
	"strings"
	"testing"
	"time"

	"app/engine"
)

func TestParseSchedule(t *testing.T) {
	tests := []struct{ spec, cron string }{
		{"hourly", "0 * * * *"},
		{"daily 03:00", "0 3 * * *"},
		{"daily 23:59", "59 23 * * *"},
		{"weekly monday 09:30", "30 9 * * 1"},
		{"weekly sunday 00:00", "0 0 * * 0"},
		{"*/15 9-17 * * 1-5", "*/15 9-17 * * 1-5"},
		{"0  12   1,15 * *", "0 12 1,15 * *"},
	}
	for _, tt := range tests {
		s, err := engine.ParseSchedule(tt.spec)
		if err != nil {
			t.Errorf("%q: %v", tt.spec, err)
			continue
		}
		if s.Cron != tt.cron || s.Spec != tt.spec {
			t.Errorf("%q: cron %q, want %q", tt.spec, s.Cron, tt.cron)
		}
	}
}

func TestParseScheduleRejects(t *testing.T) {
	tests := []struct{ spec, msg string }{
		{"", "is not a schedule"},
		{"daily", "is not a schedule"},
		{"daily 3pm", "not a time of day"},
		{"daily 24:00", "not a time of day"},
		{"weekly funday 09:00", "not a weekday"},
		{"weekly monday", "is not a schedule"},
		{"60 * * * *", "minute"},
		{"* 24 * * *", "hour"},
		{"* * 0 * *", "day of month"},
		{"* * * 13 *", "month"},
		{"* * * * 8", "day of week"},
		{"*/0 * * * *", "bad step"},
		{"5-1 * * * *", "out of range"},
		{"a * * * *", "bad value"},
		{"* * * *", "is not a schedule"},
	}
	for _, tt := range tests {
		if _, err := engine.ParseSchedule(tt.spec); err == nil || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%q: got %v, want %q", tt.spec, err, tt.msg)
		}
	}
}

func TestScheduleNext(t *testing.T) {
	at := func(s string) time.Time {
		t, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			panic(err)
		}
		return t
	}
	tests := []struct{ spec, after, want string }{
		{"hourly", "2026-12-03 14:30", "2026-12-03 15:00"},
		{"hourly", "2026-12-03 14:00", "2026-12-03 15:00"},
		{"hourly", "2026-12-31 23:59", "2027-01-01 00:00"},
		{"daily 03:00", "2026-12-03 02:59", "2026-12-03 03:00"},
		{"daily 03:00", "2026-12-03 03:00", "2026-12-04 03:00"},
		{"weekly monday 09:30", "2026-12-03 14:30", "2026-12-07 09:30"},
		{"weekly sunday 00:00", "2026-12-05 23:59", "2026-12-06 00:00"},
		{"0 0 29 2 *", "2026-12-03 00:00", "2028-02-29 00:00"},
		{"*/15 9-17 * * 1-5", "2026-12-04 17:50", "2026-12-07 09:00"},
		{"0 12 1 * 1", "2026-12-03 00:00", "2026-12-07 12:00"}, // day of month or day of week
		{"0 0 * * 7", "2026-12-03 00:00", "2026-12-06 00:00"},  // 7 is Sunday
		{"0 0 31 * *", "2026-11-15 00:00", "2026-12-31 00:00"},
	}
	for _, tt := range tests {
		s, err := engine.ParseSchedule(tt.spec)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Next(at(tt.after)).Format("2006-01-02 15:04"); got != tt.want {
			t.Errorf("%q after %s: got %s, want %s", tt.spec, tt.after, got, tt.want)
		}
	}
}
