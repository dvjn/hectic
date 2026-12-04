package engine

import (
	"math"
	"sort"
	"time"

	"go.laravel.com/date"
)

// Handler names a function in the config by its path in the project, such
// as "workflows.default.transitions[4].guard". Every VM booting the same
// config finds the same function there. Empty means none.
type Handler string

// Relative is q.now() or q.today() made while the config loads: the moment
// or day a query runs, shifted by Offset.
type Relative struct {
	Base   string // "now" or "today"
	Offset time.Duration
}

// At resolves a relative value at a moment: a time.Time for "now", a
// date.Date for "today", shifted by whole days as date arithmetic is.
func (r Relative) At(now time.Time) any {
	now = now.UTC()
	if r.Base == "today" {
		return date.Of(now).AddDays(int(r.Offset / (24 * time.Hour)))
	}
	return now.Add(r.Offset)
}

func (r Relative) String() string {
	s := "q." + r.Base + "()"
	switch {
	case r.Offset > 0:
		s += " + " + r.Offset.String()
	case r.Offset < 0:
		s += " - " + (-r.Offset).String()
	}
	return s
}

type None struct{}

type Me struct{}

// Op is a comparison from require("hectic.query"): q.ne, q.lt, q.lte, q.gt
// or q.gte.
type Op struct {
	Op    string
	Value any
}

// fromWire turns what Lua sent into Go values: dates, times, durations,
// function references and query values. Declarations stay maps.
func fromWire(v any) (any, error) {
	switch x := v.(type) {
	case []any:
		for i := range x {
			n, err := fromWire(x[i])
			if err != nil {
				return nil, err
			}
			x[i] = n
		}
		return x, nil
	case map[string]any:
		if len(x) == 1 {
			for tag, inner := range x {
				switch tag {
				case "$nil":
					return nil, nil
				case "$fn":
					p, _ := inner.(string)
					return Handler(p), nil
				case "$date":
					s, _ := inner.(string)
					return date.Parse(s)
				case "$time":
					n, _ := inner.(float64)
					sec, frac := math.Modf(n)
					return time.Unix(int64(sec), int64(frac*1e9)).UTC(), nil
				case "$duration":
					n, _ := inner.(float64)
					return time.Duration(n * float64(time.Second)), nil
				case "$relative":
					m, _ := inner.(map[string]any)
					base, _ := m["base"].(string)
					offset, _ := m["offset"].(float64)
					return Relative{Base: base, Offset: time.Duration(offset * float64(time.Second))}, nil
				}
			}
		}
		switch x["$kind"] {
		case "none":
			return None{}, nil
		case "me":
			return Me{}, nil
		case "op":
			op, _ := x["op"].(string)
			val, err := fromWire(x["value"])
			return Op{Op: op, Value: val}, err
		}
		for k := range x {
			n, err := fromWire(x[k])
			if err != nil {
				return nil, err
			}
			x[k] = n
		}
		return x, nil
	}
	return v, nil
}

func toWire(v any) any {
	switch x := v.(type) {
	case date.Date:
		return map[string]any{"$date": x.String()}
	case time.Time:
		return map[string]any{"$time": float64(x.UnixNano()) / 1e9}
	case time.Duration:
		return map[string]any{"$duration": x.Seconds()}
	case Relative:
		return map[string]any{"$relative": map[string]any{"base": x.Base, "offset": x.Offset.Seconds()}}
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = toWire(x[i])
		}
		return out
	case []string:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = toWire(val)
		}
		return out
	}
	return v
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
