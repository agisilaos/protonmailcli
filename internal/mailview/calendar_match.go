package mailview

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const calendarFlags = "dst standard weekend workweek month-start month-end quarter-start quarter-end leap-day leap-year week-start week-end shifted last-weekday"
const calendarValues = "date since before year month day weekday iso-year iso-week quarter half ordinal hour minute clock window iso-period daypart offset weekday-index week-of-month"

func calendarFlag(k string) bool {
	return isCalendar(k) && slices.Contains(strings.Fields(calendarFlags), strings.TrimPrefix(k, "cal-"))
}

func calendarPredicate(key, value string, provided bool) (predicate, error) {
	if calendarFlag(key) {
		if provided {
			return nil, fmt.Errorf("%s takes no value", key)
		}
	} else if value == "" {
		return nil, fmt.Errorf("%s requires a value", key)
	}
	k := strings.TrimPrefix(key, "cal-")
	test, err := civilTest(k, value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	return func(r *Record) bool { return !r.Date.IsZero() && test(r.civilTime) }, nil
}

type civilPredicate func(civil) bool

func clockMinute(v string) (int, bool) {
	t, err := time.Parse("15:04", v)
	return t.Hour()*60 + t.Minute(), err == nil && len(v) == 5
}

func civilTest(k, v string) (civilPredicate, error) {
	switch k {
	case "dst":
		return func(c civil) bool { return c.IsDST() }, nil
	case "standard":
		return func(c civil) bool { return !c.IsDST() }, nil
	case "weekend":
		return func(c civil) bool { return c.isoDay() > 5 }, nil
	case "workweek":
		return func(c civil) bool { return c.isoDay() <= 5 }, nil
	case "month-start":
		return func(c civil) bool { return c.Day() == 1 }, nil
	case "month-end":
		return func(c civil) bool { return c.Day() == c.monthEnd().Day() }, nil
	case "quarter-start":
		return func(c civil) bool { return c.Day() == 1 && c.Month()%3 == 1 }, nil
	case "quarter-end":
		return func(c civil) bool { return c.Month()%3 == 0 && c.Day() == c.monthEnd().Day() }, nil
	case "leap-day":
		return func(c civil) bool { return c.Month() == 2 && c.Day() == 29 }, nil
	case "leap-year":
		return func(c civil) bool { return c.yearDays() == 366 }, nil
	case "week-start":
		return func(c civil) bool { return c.isoDay() == 1 }, nil
	case "week-end":
		return func(c civil) bool { return c.isoDay() == 7 }, nil
	case "shifted":
		return func(c civil) bool { return c.shift() != 0 }, nil
	case "last-weekday":
		return func(c civil) bool { return c.Day()+7 > c.monthEnd().Day() }, nil
	case "date", "since", "before":
		target, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return nil, fmt.Errorf("expected YYYY-MM-DD")
		}
		return func(c civil) bool {
			switch k {
			case "since":
				return !c.date().Before(target)
			case "before":
				return c.date().Before(target)
			default:
				return c.date().Equal(target)
			}
		}, nil
	case "iso-period":
		year, week, _ := strings.Cut(v, "-W")
		y, e := decimalLine(year)
		w, f := decimalLine(week)
		_, last := time.Date(y, 12, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
		if e != nil || f != nil || len(year) != 4 || len(week) != 2 || w < 1 || w > last {
			return nil, fmt.Errorf("expected a valid YYYY-Www")
		}
		return func(c civil) bool { return c.group("iso-week") == v }, nil
	case "weekday":
		for d := time.Sunday; d <= time.Saturday; d++ {
			if strings.EqualFold(d.String(), v) {
				return func(c civil) bool { return c.Weekday() == d }, nil
			}
		}
		return nil, fmt.Errorf("expected full weekday name")
	case "clock":
		n, ok := clockMinute(v)
		if !ok {
			return nil, fmt.Errorf("expected HH:MM")
		}
		return func(c civil) bool { return c.minute() == n }, nil
	case "window":
		a, b, _ := strings.Cut(v, "-")
		start, ok := clockMinute(a)
		end, valid := clockMinute(b)
		if !ok || !valid || start == end {
			return nil, fmt.Errorf("expected HH:MM-HH:MM with different endpoints")
		}
		return func(c civil) bool {
			n := c.minute()
			if start > end {
				return n >= start || n < end
			}
			return n >= start && n < end
		}, nil
	case "daypart":
		if !slices.Contains([]string{"night", "morning", "afternoon", "evening"}, v) {
			return nil, fmt.Errorf("expected night, morning, afternoon or evening")
		}
		return func(c civil) bool { return c.part() == v }, nil
	case "offset":
		if len(v) != 6 && len(v) != 9 || v[0] != '+' && v[0] != '-' {
			return nil, fmt.Errorf("expected signed HH:MM or HH:MM:SS")
		}
		_, ok := clockMinute(v[1:6])
		if !ok || v == "-00:00" {
			return nil, fmt.Errorf("invalid offset")
		}
		if len(v) == 9 {
			sec, err := decimalLine(v[7:])
			if err != nil || v[6] != ':' || sec < 1 || sec > 59 {
				return nil, fmt.Errorf("invalid offset seconds")
			}
		}
		return func(c civil) bool { return c.offsetLabel() == v }, nil
	}
	bounds := map[string][2]int{"year": {0, 9999}, "iso-year": {0, 9999}, "month": {1, 12}, "day": {1, 31}, "iso-week": {1, 53}, "quarter": {1, 4}, "half": {1, 2}, "ordinal": {1, 366}, "hour": {0, 23}, "minute": {0, 59}, "weekday-index": {1, 5}, "week-of-month": {1, 6}}
	limits, ok := bounds[k]
	n, err := decimalLine(v)
	if !ok || err != nil || n < limits[0] || n > limits[1] {
		return nil, fmt.Errorf("expected a decimal integer from %d to %d", limits[0], limits[1])
	}
	return func(c civil) bool { return c.field(k) == n }, nil
}
