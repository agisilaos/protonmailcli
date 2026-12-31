package mailview

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Keep the command usable without system zone files.
)

const calendarFields = "date clock offset dst zone source year month day weekday iso-day iso-year iso-week ordinal quarter half hour minute minute-of-day minute-of-week week-start week-end month-start month-end quarter-start quarter-end days-in-month days-left days-left-year week-of-month weekday-index weekend leap-year utc-shift daypart"
const calendarReports = "date year month quarter half iso-week weekday hour weekday-hour daypart day-kind month-day month-of-year offset dst week-start quarter-hour date-hour weekday-part week-of-month"
const calendarOrders = "date clock iso-day minute-of-week ordinal month day iso-week offset weekday-index"

var calendarFieldNames = calendarNames(calendarFields)
var zoneName = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)

func calendarNames(list string) []string {
	names := strings.Fields(list)
	for i, k := range names {
		names[i] = "cal-" + k
	}
	return names
}

func (p *Plan) configureCalendar(o *Options) error {
	used := p.view == "calendar" || isCalendar(p.report) || isCalendar(p.order) || slices.ContainsFunc(p.fields, isCalendar) || slices.ContainsFunc(o.all, isCalendar) || slices.ContainsFunc(o.anyOf, isCalendar) || slices.ContainsFunc(o.excluded, isCalendar)
	if len(o.zones) == 0 {
		if used {
			p.zone = time.UTC
		}
		return nil
	}
	if !used {
		return fmt.Errorf("--calendar-zone requires --view calendar or a cal- condition, field, sort or report")
	}
	if len(o.zones) > 1 {
		return fmt.Errorf("--calendar-zone cannot be repeated")
	}
	name := o.zones[0]
	lower := strings.ToLower(name)
	if !zoneName.MatchString(name) || lower == "local" || lower == "localtime" || strings.HasPrefix(lower, "right/") || strings.HasPrefix(lower, "posix/") {
		return fmt.Errorf("--calendar-zone requires UTC or a named time zone")
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return fmt.Errorf("unknown --calendar-zone %q", name)
	}
	p.zone = zone
	return nil
}

func isCalendar(key string) bool { return strings.HasPrefix(key, "cal-") }

// Civil arithmetic uses date labels at UTC midnight. A local day can
// have fewer or more than 24 hours, or even lack a local midnight.
type civil struct{ time.Time }

func (c civil) date() time.Time {
	y, m, d := c.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
func (c civil) isoDay() int { return (int(c.Weekday())+6)%7 + 1 }
func (c civil) minute() int { return c.Hour()*60 + c.Minute() }
func (c civil) weekRow() int {
	// The first row includes blank days preceding the first of the month.
	leading := (int(c.monthStart().Weekday()) + 6) % 7
	return (leading+c.Day()-1)/7 + 1
}
func (c civil) quarter() int { return (int(c.Month())-1)/3 + 1 }
func (c civil) part() string {
	return [...]string{"night", "morning", "afternoon", "evening"}[c.Hour()/6]
}
func (c civil) monthStart() time.Time { return time.Date(c.Year(), c.Month(), 1, 0, 0, 0, 0, time.UTC) }
func (c civil) monthEnd() time.Time   { return c.monthStart().AddDate(0, 1, -1) }
func (c civil) yearDays() int         { return time.Date(c.Year(), 12, 31, 0, 0, 0, 0, time.UTC).YearDay() }
func (c civil) offset() int           { _, seconds := c.Zone(); return seconds }
func (c civil) offsetLabel() string {
	n := c.offset()
	sign := "+"
	if n < 0 {
		sign = "-"
		n = -n
	}
	label := fmt.Sprintf("%s%02d:%02d", sign, n/3600, n/60%60)
	if n%60 != 0 {
		label += fmt.Sprintf(":%02d", n%60)
	}
	return label
}
func (c civil) shift() int {
	t := c.UTC()
	return int(c.date().Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
}

func (c civil) field(key string) any {
	switch key {
	case "date":
		return c.Format(time.DateOnly)
	case "clock":
		return c.Format(time.TimeOnly)
	case "offset":
		return c.offsetLabel()
	case "dst":
		return c.IsDST()
	case "year":
		return c.Year()
	case "month":
		return int(c.Month())
	case "day":
		return c.Day()
	case "weekday":
		return c.Weekday().String()
	case "iso-day":
		return c.isoDay()
	case "iso-year":
		y, _ := c.ISOWeek()
		return y
	case "iso-week":
		_, w := c.ISOWeek()
		return w
	case "ordinal":
		return c.YearDay()
	case "quarter":
		return c.quarter()
	case "half":
		return (int(c.Month())-1)/6 + 1
	case "hour":
		return c.Hour()
	case "minute":
		return c.Minute()
	case "minute-of-day":
		return c.minute()
	case "minute-of-week":
		return (c.isoDay()-1)*1440 + c.minute()
	case "week-start":
		return c.date().AddDate(0, 0, 1-c.isoDay()).Format(time.DateOnly)
	case "week-end":
		return c.date().AddDate(0, 0, 7-c.isoDay()).Format(time.DateOnly)
	case "month-start":
		return c.monthStart().Format(time.DateOnly)
	case "month-end":
		return c.monthEnd().Format(time.DateOnly)
	case "quarter-start":
		return c.monthStart().AddDate(0, -((int(c.Month()) - 1) % 3), 0).Format(time.DateOnly)
	case "quarter-end":
		return c.monthStart().AddDate(0, 3-(int(c.Month())-1)%3, -1).Format(time.DateOnly)
	case "days-in-month":
		return c.monthEnd().Day()
	case "days-left":
		return c.monthEnd().Day() - c.Day()
	case "days-left-year":
		return c.yearDays() - c.YearDay()
	case "week-of-month":
		return c.weekRow()
	case "weekday-index":
		return (c.Day()-1)/7 + 1
	case "weekend":
		return c.isoDay() > 5
	case "leap-year":
		return c.yearDays() == 366
	case "utc-shift":
		return c.shift()
	case "daypart":
		return c.part()
	}
	return nil
}

func (r *Record) calendarField(key string) any {
	if key == "cal-zone" {
		return r.civilTime.Location().String()
	}
	if key == "cal-source" {
		return r.dateSource
	}
	if r.Date.IsZero() {
		return nil
	}
	return r.civilTime.field(strings.TrimPrefix(key, "cal-"))
}

func (c civil) group(key string) string {
	switch key {
	case "year":
		return c.Format("2006")
	case "month":
		return c.Format("2006-01")
	case "quarter":
		return fmt.Sprintf("%04d-Q%d", c.Year(), c.quarter())
	case "half":
		return fmt.Sprintf("%04d-H%d", c.Year(), c.field("half"))
	case "iso-week":
		y, w := c.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case "hour":
		return c.Format("15")
	case "weekday-hour":
		return c.Format("Monday 15")
	case "day-kind":
		if c.isoDay() > 5 {
			return "weekend"
		}
		return "weekday"
	case "month-day":
		return c.Format("01-02")
	case "month-of-year":
		return c.Format("01")
	case "dst":
		if c.IsDST() {
			return "daylight"
		}
		return "standard"
	case "quarter-hour":
		return fmt.Sprintf("%02d:%02d", c.Hour(), c.Minute()/15*15)
	case "date-hour":
		return c.Format("2006-01-02 15") + c.offsetLabel()
	case "weekday-part":
		return c.Weekday().String() + " " + c.part()
	default:
		return fmt.Sprint(c.field(key))
	}
}
