# Read mail in a chosen time zone

Use `--calendar-zone Europe/Athens` with `--view calendar` or any `cal-`
field, condition, report or sort. The default is UTC. The calendar view
returns the ID and all calendar fields. Select individual fields with
`--fields`. Both work on `message get`, `draft get`, `draft list`,
`search messages` and `search drafts`. The last three commands also
support calendar conditions, sorting and grouped reports.

For example, run these commands inside an existing local simulation.

```bash
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --calendar-zone Europe/Athens --match cal-window=23:00-06:00 --fields id,cal-date,cal-clock,cal-offset
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --calendar-zone America/New_York --report cal-weekday-hour --top 5
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json draft list --sort=-cal-minute-of-week --view calendar
```

## Dates and boundaries

Calendar requests add `data.calendarZone` to JSON, including when you
request only IDs or counts. Supply one named zone available through Go's
time zone database, such as `Asia/Kathmandu`, or UTC. The binary includes
fallback time zone data. Use the standard capitalization of zone names
for portability. System databases can differ in accepted aliases and
historical rules. Empty names, Local, localtime, right/ and posix/
zones, repeated zones and zones without a calendar option are invalid.
Invalid options exit 2 before configuration or mail access.

Bridge uses the decoded `Date` header, which may differ from arrival time.
Local simulations use message `sentAt` or draft `createdAt`. An undated
record has null calendar fields except `cal-zone` and `cal-source`, which
describe the selected zone and source field even if the date is missing.
It matches no calendar test, so a calendar exclusion alone keeps it.
It sorts last in either direction and
contributes to the report total without entering a calendar group.

The zone affects only calendar options. Existing UTC fields, group metrics,
cluster keys, server search criteria and paging rules keep their meanings.
Use the same zone and options on subsequent pages. No extra mail is fetched.

Each timestamp is converted to the chosen zone before comparison. Clock
filters match both occurrences of a repeated hour. No messages fall in a
skipped hour. Use `cal-offset` to distinguish repeated times, or group by
`cal-date-hour` to include the offset in each hour key. Period boundaries
are calendar labels. Day counts ignore changes in elapsed hours.

Calendar weeks start Monday. The week containing January 4 starts the ISO
week year. The calendar row containing the first of a month is row one.
Weekday occurrence counts the first, second and subsequent instances of
the same weekday in the month. Dayparts start at 00:00 (night), 06:00
(morning), 12:00 (afternoon) and 18:00 (evening). All clocks use 24 hours.

## Fields

Dates use YYYY-MM-DD. Clocks use HH:MM:SS with fractional seconds omitted.
Offsets use signed HH:MM with :SS for nonzero historical offset seconds.
ISO weekdays run from Monday (1) through Sunday (7). Minutes since the
start of the day or week begin at zero. Other calendar indexes begin at one.

| Field | Use |
| --- | --- |
| `cal-date` | Read the local calendar date |
| `cal-clock` | Show wall time to the second |
| `cal-offset` | Include the actual UTC offset |
| `cal-dst` | Identify daylight saving time |
| `cal-zone` | Return the selected location |
| `cal-source` | Identify which timestamp was used |
| `cal-year` | Extract calendar year |
| `cal-month` | Return the month number |
| `cal-day` | Extract the day of month |
| `cal-weekday` | Spell out the local weekday |
| `cal-iso-day` | Return ISO weekday number |
| `cal-iso-year` | Determine the ISO week year |
| `cal-iso-week` | Extract the ISO week number |
| `cal-ordinal` | Measure day of year |
| `cal-quarter` | Return the calendar quarter |
| `cal-half` | Identify the calendar half year |
| `cal-hour` | Return the local hour |
| `cal-minute` | Extract minute within the hour |
| `cal-minute-of-day` | Measure the clock in minutes since midnight |
| `cal-minute-of-week` | Place mail within a Monday-based week |
| `cal-week-start` | Find the Monday starting the week |
| `cal-week-end` | Find the Sunday ending the week |
| `cal-month-start` | Return the first date of the month |
| `cal-month-end` | Return the last date of the month |
| `cal-quarter-start` | Locate the start of the quarter |
| `cal-quarter-end` | Locate the closing date of the quarter |
| `cal-days-in-month` | Measure calendar month length |
| `cal-days-left` | Count dates remaining after this day in the month |
| `cal-days-left-year` | Count dates remaining after this day in the year |
| `cal-week-of-month` | Identify the Monday-based calendar row |
| `cal-weekday-index` | Identify which occurrence of this weekday falls in the month |
| `cal-weekend` | Mark Saturdays and Sundays |
| `cal-leap-year` | Mark leap years |
| `cal-utc-shift` | Measure the date shift from UTC in days |
| `cal-daypart` | Show the six-hour time band |

## Conditions

Use these tests with `--match`, `--any` or `--exclude`. Use dates in
YYYY-MM-DD and ISO periods in YYYY-Www. Clock minutes use HH:MM from
00:00 through 23:59. Windows include the start, exclude the end and can
cross midnight. Equal endpoints are invalid. Weekday names are full
English names ignoring case. Daypart names are lowercase.

Numeric tests use unsigned decimal notation. Years accept 0–9999, months
1–12, days 1–31, ISO week numbers 1–53, quarters 1–4, halves 1–2 and
ordinals 1–366. Hours run from 0 to 23, minutes 0 to 59, weekday indexes
1 to 5 and month rows 1 to 6. Offsets match the displayed signed value
exactly. Use +00:00 for UTC.

| Example | Use |
| --- | --- |
| `cal-date=2026-01-01` | Match the local date across UTC midnight |
| `cal-since=2026-10-01` | Set an inclusive local start date |
| `cal-before=2025-01-01` | Set an exclusive local end date |
| `cal-year=2024` | Limit results to a calendar year |
| `cal-month=10` | Find a recurring month across years |
| `cal-day=30` | Find a recurring day of month |
| `cal-weekday=Thursday` | Filter by local weekday name |
| `cal-iso-year=2025` | Match ISO week year across December |
| `cal-iso-week=1` | Match the same ISO week number across years |
| `cal-quarter=3` | Filter by quarter across years |
| `cal-half=2` | Filter by half year |
| `cal-ordinal=60` | Find a specific day of year |
| `cal-hour=3` | Match both occurrences of a repeated hour |
| `cal-minute=30` | Select a minute within any hour |
| `cal-clock=11:45` | Match a precise clock minute |
| `cal-window=23:00-01:00` | Search a window crossing midnight |
| `cal-iso-period=2026-W13` | Match one ISO week in a specific year |
| `cal-daypart=morning` | Filter morning mail |
| `cal-offset=+03:00` | Select a UTC offset across seasons |
| `cal-dst` | Keep daylight saving timestamps |
| `cal-standard` | Keep standard time timestamps |
| `cal-weekend` | Collect weekend mail |
| `cal-workweek` | Collect Monday through Friday mail |
| `cal-month-start` | Find the first day of a month |
| `cal-month-end` | Find the last day of a month |
| `cal-quarter-start` | Find dates opening a quarter |
| `cal-quarter-end` | Find dates closing a quarter |
| `cal-leap-day` | Find February 29 |
| `cal-leap-year` | Find mail in leap years |
| `cal-week-start` | Find Mondays |
| `cal-week-end` | Find Sundays |
| `cal-shifted` | Find dates differing from UTC |
| `cal-last-weekday` | Find the last occurrence of a weekday within a month |
| `cal-weekday-index=5` | Select fifth weekday occurrences |
| `cal-week-of-month=6` | Match the sixth Monday-based calendar row |

## Reports

Use the usual [group filters and ordering](mail-rollups.md). Recurring
clock buckets combine dates. The quarter hour is rounded down to the
start of its fifteen-minute interval. ISO week keys include the ISO year.

| Key | Use |
| --- | --- |
| `cal-date` | Count messages per local date |
| `cal-year` | Compare calendar years |
| `cal-month` | Track volume by local year and month |
| `cal-quarter` | Compare sequential quarters |
| `cal-half` | Compare sequential half years |
| `cal-iso-week` | Follow activity by ISO week and year |
| `cal-weekday` | Compare weekdays in the selected zone |
| `cal-hour` | Profile the daily delivery cycle |
| `cal-weekday-hour` | Break weekday traffic down by clock hour |
| `cal-daypart` | Compare six-hour intervals |
| `cal-day-kind` | Contrast weekend and weekday traffic |
| `cal-month-day` | Find recurring anniversaries across years |
| `cal-month-of-year` | Compare seasons by calendar month |
| `cal-offset` | Compare UTC offset periods |
| `cal-dst` | Compare standard and daylight time volume |
| `cal-week-start` | Group under each local Monday |
| `cal-quarter-hour` | Count mail in recurring fifteen-minute slots |
| `cal-date-hour` | Separate the two repeated hours by offset |
| `cal-weekday-part` | Compare time bands by weekday |
| `cal-week-of-month` | Compare calendar rows across months |

## Sorting

Prefix the key with a minus for descending order. Clock sorting compares
whole seconds within the day. Ties follow the usual [mail view](mail-views.md)
rules. Use the existing date sort to order by absolute instant.

| Key | Use |
| --- | --- |
| `cal-date` | Sort by local date while keeping stable same-day ties |
| `cal-clock` | Sort by time of day across dates |
| `cal-iso-day` | Arrange weekdays from Monday to Sunday |
| `cal-minute-of-week` | Order the weekly delivery cycle |
| `cal-ordinal` | Sort by annual position across years |
| `cal-month` | Compare month numbers across years |
| `cal-day` | Arrange by recurring day of month |
| `cal-iso-week` | Rank by ISO week number across years |
| `cal-offset` | Order by signed UTC offset |
| `cal-weekday-index` | Order by weekday occurrence within a month |
