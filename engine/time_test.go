package engine_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
)

func TestClock(t *testing.T) {
	res := mustProbe(t, `return q.now(), q.today(), tostring(q.now()), tostring(q.today())`, nil)
	want := []any{fixedNow, date.Date{Year: 2026, Month: 12, Day: 3}, "2026-12-03T14:30:00Z", "2026-12-03"}
	if fmt.Sprint(res) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", res, want)
	}
}

func TestTimeExpressions(t *testing.T) {
	tests := []struct{ expr, want string }{
		// Dates.
		{`q.today() + time.days(1)`, "2026-12-04"},
		{`time.days(1) + q.today()`, "2026-12-04"},
		{`q.today() - time.days(3)`, "2026-11-30"},
		{`q.today() + time.weeks(5)`, "2027-01-07"},
		{`q.today() + time.days(1.9)`, "2026-12-04"},
		{`q.today() - time.days(1.9)`, "2026-12-02"},
		{`q.today() + time.hours(23)`, "2026-12-03"},
		{`(q.today() + time.days(28)) - q.today()`, "28d"},
		{`q.today():weekday()`, "thursday"},
		{`(q.today() + time.days(4)):weekday()`, "monday"},
		{`q.today().year .. "/" .. q.today().month .. "/" .. q.today().day`, "2026/12/3"},
		{`q.today() < q.today() + time.days(1)`, "true"},
		{`q.today() == q.today()`, "true"},
		{`q.today() <= q.today() - time.days(1)`, "false"},
		// Leap years and month ends.
		{`(q.today() + time.days(88)):weekday()`, "monday"},
		{`q.today() - time.days(365 * 2 + 280)`, "2024-02-27"},
		{`q.today() - time.days(365 * 2 + 278)`, "2024-02-29"},
		{`q.today() - time.days(365 * 2 + 277)`, "2024-03-01"},
		{`q.today() + time.days(29)`, "2027-01-01"},
		{`q.today() - time.days(20790)`, "1970-01-01"},
		{`q.today() - time.days(20791)`, "1969-12-31"},
		// Times.
		{`q.now() + time.hours(1.5)`, "2026-12-03T16:00:00Z"},
		{`q.now() - time.days(14)`, "2026-11-19T14:30:00Z"},
		{`q.now() + time.hours(10)`, "2026-12-04T00:30:00Z"},
		{`(q.now() + time.hours(10)) - q.now()`, "10h"},
		{`q.now() > q.now() - time.hours(1)`, "true"},
		{`q.now():date()`, "2026-12-03"},
		{`q.now() + time.hours(1/3600 * 0.25)`, "2026-12-03T14:30:00.250Z"},
		// Durations.
		{`time.days(1) + time.hours(2)`, "1d 2h"},
		{`time.hours(1.5)`, "1h 30m"},
		{`time.hours(-26)`, "-1d 2h"},
		{`time.days(0)`, "0s"},
		{`time.hours(1) * 3`, "3h"},
		{`2 * time.hours(1)`, "2h"},
		{`time.days(1) / 4`, "6h"},
		{`time.days(1) / time.hours(6)`, "4"},
		{`-time.days(2)`, "-2d"},
		{`time.weeks(1) - time.days(1)`, "6d"},
		{`time.hours(1) < time.days(1)`, "true"},
		{`time.days(7) == time.weeks(1)`, "true"},
		{`time.hours(47):days()`, "1"},
		{`time.hours(-47):days()`, "-1"},
		{`time.days(20):weeks()`, "2"},
		{`time.days(1.5):hours()`, "36"},
		{`time.hours(1) / 3600 * 90`, "1m 30s"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			res := mustProbe(t, "return tostring("+tt.expr+")", nil)
			if res[0] != tt.want {
				t.Fatalf("%s = %v, want %s", tt.expr, res[0], tt.want)
			}
		})
	}
}

func TestTimeMistakes(t *testing.T) {
	tests := []struct{ expr, msg string }{
		{`q.today() + 1`, "cannot add a date and a number"},
		{`q.today() + q.today()`, "cannot add a date and a date"},
		{`q.now() + q.today()`, "cannot add a time and a date"},
		{`q.today() - q.now()`, "cannot subtract a date and a time"},
		{`time.days(1) - q.today()`, "cannot subtract a duration and a date"},
		{`q.today() < q.now()`, "attempt to compare"},
		{`time.days(1) < 5`, "attempt to compare"},
		{`time.days(1) * time.days(1)`, "cannot multiply a duration and a duration"},
		{`time.days("x")`, "time.days takes a number, got string"},
		{`time.hours(0/0)`, "time.hours takes a number"},
		{`time.weeks(math.huge)`, "time.weeks takes a number"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			_, err := probe(t, "\n\n        return "+tt.expr, nil)
			if err == nil || !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("%s: got %v, want %q", tt.expr, err, tt.msg)
			}
		})
	}
}

func TestTimeValuesAreImmutable(t *testing.T) {
	for _, code := range []string{
		`local d = q.today() d.day = 4`,
		`local d = time.days(1) d.extra = true`,
		`setmetatable(q.today(), {})`,
	} {
		t.Run(code, func(t *testing.T) {
			_, err := probe(t, code, nil)
			if err == nil {
				t.Fatalf("%s must fail", code)
			}
		})
	}
}

func TestRawsetCannotChangeATimeValue(t *testing.T) {
	res := mustProbe(t, `
        local d = q.today()
        rawset(d, "d", 0)
        rawset(d, "s", 0)
        return tostring(d)`, nil)
	if res[0] != "2026-12-03" {
		t.Fatalf("got %v", res)
	}
}

func TestTimeValuesDontLeakTheirMetatables(t *testing.T) {
	res := mustProbe(t, `return getmetatable(q.today()), getmetatable(q.now()), getmetatable(time.days(1))`, nil)
	if fmt.Sprint(res) != "[date time duration]" {
		t.Fatalf("got %v", res)
	}
}

func TestDatesAcrossManyYears(t *testing.T) {
	// Every 97 days for 400 years: tostring agrees with Go's calendar.
	res := mustProbe(t, `
        local out = {}
        local d = q.today() - time.days(365 * 200)
        for i = 1, 1500 do
          table.insert(out, tostring(d) .. " " .. d:weekday())
          d = d + time.days(97)
        end
        return table.concat(out, ",")`, nil)
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -365*200)
	for i, got := range strings.Split(res[0].(string), ",") {
		day := start.AddDate(0, 0, 97*i)
		want := day.Format(time.DateOnly) + " " + strings.ToLower(day.Weekday().String())
		if got != want {
			t.Fatalf("step %d: got %s, want %s", i, got, want)
		}
	}
}

func TestInvalidDateFromTheHost(t *testing.T) {
	host := func(name string, args []any) (any, error) {
		if name == "today" {
			return "2026-02-30", nil
		}
		return clock()(name, args)
	}
	_, err := probe(t, `return q.today()`, host)
	if err == nil || !strings.Contains(err.Error(), "invalid date") {
		t.Fatalf("got %v", err)
	}
}
