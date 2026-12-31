package app

import (
	"os"
	"strings"
	"testing"
)

const calendarState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "New year",
      "body": "Sample",
      "sentAt": "2025-12-31T22:15:00Z"
    },
    "m2": {
      "id": "m2",
      "subject": "Early call",
      "body": "Sample",
      "sentAt": "2026-10-25T00:30:00Z"
    },
    "m3": {
      "id": "m3",
      "subject": "Late call",
      "body": "Sample",
      "sentAt": "2026-10-25T01:30:00Z"
    },
    "m4": {
      "id": "m4",
      "subject": "Leap day",
      "body": "Sample",
      "sentAt": "2024-02-29T09:45:00Z"
    },
    "m5": {
      "id": "m5",
      "subject": "Spring forward",
      "body": "Sample",
      "sentAt": "2026-03-29T01:10:00Z"
    },
    "m6": {
      "id": "m6",
      "subject": "Quarter close",
      "body": "Sample",
      "sentAt": "2026-09-30T20:55:00Z"
    },
    "m7": {
      "id": "m7",
      "subject": "Undated",
      "body": "Sample"
    },
    "m8": {
      "id": "m8",
      "subject": "ISO rollover",
      "body": "Sample",
      "sentAt": "2024-12-30T10:00:00Z"
    }
  }
}`

func TestMailCalendar(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(calendarState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-date", "rows.0.cal-date", "\"2026-01-01\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-clock", "rows.0.cal-clock", "\"00:15:00\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-offset", "rows.0.cal-offset", "\"+02:00\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-dst", "rows.0.cal-dst", "false"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-zone", "rows.0.cal-zone", "\"Europe/Athens\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-source", "rows.0.cal-source", "\"sentAt\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-year", "rows.0.cal-year", "2026"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-month", "rows.0.cal-month", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-day", "rows.0.cal-day", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-weekday", "rows.0.cal-weekday", "\"Thursday\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-iso-day", "rows.0.cal-iso-day", "4"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-iso-year", "rows.0.cal-iso-year", "2026"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-iso-week", "rows.0.cal-iso-week", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-ordinal", "rows.0.cal-ordinal", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-quarter", "rows.0.cal-quarter", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-half", "rows.0.cal-half", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-hour", "rows.0.cal-hour", "0"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-minute", "rows.0.cal-minute", "15"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-minute-of-day", "rows.0.cal-minute-of-day", "15"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-minute-of-week", "rows.0.cal-minute-of-week", "4335"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-week-start", "rows.0.cal-week-start", "\"2025-12-29\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-week-end", "rows.0.cal-week-end", "\"2026-01-04\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-month-start", "rows.0.cal-month-start", "\"2026-01-01\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-month-end", "rows.0.cal-month-end", "\"2026-01-31\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-quarter-start", "rows.0.cal-quarter-start", "\"2026-01-01\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-quarter-end", "rows.0.cal-quarter-end", "\"2026-03-31\""},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-days-in-month", "rows.0.cal-days-in-month", "31"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-days-left", "rows.0.cal-days-left", "30"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-days-left-year", "rows.0.cal-days-left-year", "364"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-week-of-month", "rows.0.cal-week-of-month", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-weekday-index", "rows.0.cal-weekday-index", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-weekend", "rows.0.cal-weekend", "false"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-leap-year", "rows.0.cal-leap-year", "false"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-utc-shift", "rows.0.cal-utc-shift", "1"},
		{"message get --message-id m1 --calendar-zone Europe/Athens --fields cal-daypart", "rows.0.cal-daypart", "\"night\""},
		{"search messages --calendar-zone Europe/Athens --match cal-date=2026-01-01 --view ids", "ids", "[\"m1\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-since=2026-10-01 --view ids", "ids", "[\"m2\", \"m3\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-before=2025-01-01 --view ids", "ids", "[\"m4\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-year=2024 --view ids", "ids", "[\"m4\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-month=10 --view ids", "ids", "[\"m2\", \"m3\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-day=30 --view ids", "ids", "[\"m6\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-weekday=Thursday --view ids", "ids", "[\"m1\", \"m4\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-iso-year=2025 --view ids", "ids", "[\"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-iso-week=1 --view ids", "ids", "[\"m1\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-quarter=3 --view ids", "ids", "[\"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-half=2 --view ids", "ids", "[\"m2\", \"m3\", \"m6\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-ordinal=60 --view ids", "ids", "[\"m4\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-hour=3 --view ids", "ids", "[\"m2\", \"m3\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-minute=30 --view ids", "ids", "[\"m2\", \"m3\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-clock=11:45 --view ids", "ids", "[\"m4\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-window=23:00-01:00 --view ids", "ids", "[\"m1\", \"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-iso-period=2026-W13 --view ids", "ids", "[\"m5\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-daypart=morning --view ids", "ids", "[\"m4\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-offset=+03:00 --view ids", "ids", "[\"m2\", \"m5\", \"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-dst --view ids", "ids", "[\"m2\", \"m5\", \"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-standard --view ids", "ids", "[\"m1\", \"m3\", \"m4\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-weekend --view ids", "ids", "[\"m2\", \"m3\", \"m5\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-workweek --view ids", "ids", "[\"m1\", \"m4\", \"m6\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-month-start --view ids", "ids", "[\"m1\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-month-end --view ids", "ids", "[\"m4\", \"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-quarter-start --view ids", "ids", "[\"m1\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-quarter-end --view ids", "ids", "[\"m6\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-leap-day --view ids", "ids", "[\"m4\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-leap-year --view ids", "ids", "[\"m4\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-week-start --view ids", "ids", "[\"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-week-end --view ids", "ids", "[\"m2\", \"m3\", \"m5\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-shifted --view ids", "ids", "[\"m1\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-last-weekday --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m5\", \"m6\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-weekday-index=5 --view ids", "ids", "[\"m4\", \"m5\", \"m6\", \"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --match cal-week-of-month=6 --view ids", "ids", "[\"m8\"]"},
		{"search messages --calendar-zone Europe/Athens --report cal-date", "groups", "[{\"key\": \"2026-10-25\", \"count\": 2}, {\"key\": \"2024-02-29\", \"count\": 1}, {\"key\": \"2024-12-30\", \"count\": 1}, {\"key\": \"2026-01-01\", \"count\": 1}, {\"key\": \"2026-03-29\", \"count\": 1}, {\"key\": \"2026-09-30\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-year", "groups", "[{\"key\": \"2026\", \"count\": 5}, {\"key\": \"2024\", \"count\": 2}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-month", "groups", "[{\"key\": \"2026-10\", \"count\": 2}, {\"key\": \"2024-02\", \"count\": 1}, {\"key\": \"2024-12\", \"count\": 1}, {\"key\": \"2026-01\", \"count\": 1}, {\"key\": \"2026-03\", \"count\": 1}, {\"key\": \"2026-09\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-quarter", "groups", "[{\"key\": \"2026-Q1\", \"count\": 2}, {\"key\": \"2026-Q4\", \"count\": 2}, {\"key\": \"2024-Q1\", \"count\": 1}, {\"key\": \"2024-Q4\", \"count\": 1}, {\"key\": \"2026-Q3\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-half", "groups", "[{\"key\": \"2026-H2\", \"count\": 3}, {\"key\": \"2026-H1\", \"count\": 2}, {\"key\": \"2024-H1\", \"count\": 1}, {\"key\": \"2024-H2\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-iso-week", "groups", "[{\"key\": \"2026-W43\", \"count\": 2}, {\"key\": \"2024-W09\", \"count\": 1}, {\"key\": \"2025-W01\", \"count\": 1}, {\"key\": \"2026-W01\", \"count\": 1}, {\"key\": \"2026-W13\", \"count\": 1}, {\"key\": \"2026-W40\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-weekday", "groups", "[{\"key\": \"Sunday\", \"count\": 3}, {\"key\": \"Thursday\", \"count\": 2}, {\"key\": \"Monday\", \"count\": 1}, {\"key\": \"Wednesday\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-hour", "groups", "[{\"key\": \"03\", \"count\": 2}, {\"key\": \"00\", \"count\": 1}, {\"key\": \"04\", \"count\": 1}, {\"key\": \"11\", \"count\": 1}, {\"key\": \"12\", \"count\": 1}, {\"key\": \"23\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-weekday-hour", "groups", "[{\"key\": \"Sunday 03\", \"count\": 2}, {\"key\": \"Monday 12\", \"count\": 1}, {\"key\": \"Sunday 04\", \"count\": 1}, {\"key\": \"Thursday 00\", \"count\": 1}, {\"key\": \"Thursday 11\", \"count\": 1}, {\"key\": \"Wednesday 23\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-daypart", "groups", "[{\"key\": \"night\", \"count\": 4}, {\"key\": \"afternoon\", \"count\": 1}, {\"key\": \"evening\", \"count\": 1}, {\"key\": \"morning\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-day-kind", "groups", "[{\"key\": \"weekday\", \"count\": 4}, {\"key\": \"weekend\", \"count\": 3}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-month-day", "groups", "[{\"key\": \"10-25\", \"count\": 2}, {\"key\": \"01-01\", \"count\": 1}, {\"key\": \"02-29\", \"count\": 1}, {\"key\": \"03-29\", \"count\": 1}, {\"key\": \"09-30\", \"count\": 1}, {\"key\": \"12-30\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-month-of-year", "groups", "[{\"key\": \"10\", \"count\": 2}, {\"key\": \"01\", \"count\": 1}, {\"key\": \"02\", \"count\": 1}, {\"key\": \"03\", \"count\": 1}, {\"key\": \"09\", \"count\": 1}, {\"key\": \"12\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-offset", "groups", "[{\"key\": \"+02:00\", \"count\": 4}, {\"key\": \"+03:00\", \"count\": 3}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-dst", "groups", "[{\"key\": \"standard\", \"count\": 4}, {\"key\": \"daylight\", \"count\": 3}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-week-start", "groups", "[{\"key\": \"2026-10-19\", \"count\": 2}, {\"key\": \"2024-02-26\", \"count\": 1}, {\"key\": \"2024-12-30\", \"count\": 1}, {\"key\": \"2025-12-29\", \"count\": 1}, {\"key\": \"2026-03-23\", \"count\": 1}, {\"key\": \"2026-09-28\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-quarter-hour", "groups", "[{\"key\": \"03:30\", \"count\": 2}, {\"key\": \"00:15\", \"count\": 1}, {\"key\": \"04:00\", \"count\": 1}, {\"key\": \"11:45\", \"count\": 1}, {\"key\": \"12:00\", \"count\": 1}, {\"key\": \"23:45\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-date-hour", "groups", "[{\"key\": \"2024-02-29 11+02:00\", \"count\": 1}, {\"key\": \"2024-12-30 12+02:00\", \"count\": 1}, {\"key\": \"2026-01-01 00+02:00\", \"count\": 1}, {\"key\": \"2026-03-29 04+03:00\", \"count\": 1}, {\"key\": \"2026-09-30 23+03:00\", \"count\": 1}, {\"key\": \"2026-10-25 03+02:00\", \"count\": 1}, {\"key\": \"2026-10-25 03+03:00\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-weekday-part", "groups", "[{\"key\": \"Sunday night\", \"count\": 3}, {\"key\": \"Monday afternoon\", \"count\": 1}, {\"key\": \"Thursday morning\", \"count\": 1}, {\"key\": \"Thursday night\", \"count\": 1}, {\"key\": \"Wednesday evening\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --report cal-week-of-month", "groups", "[{\"key\": \"5\", \"count\": 3}, {\"key\": \"4\", \"count\": 2}, {\"key\": \"1\", \"count\": 1}, {\"key\": \"6\", \"count\": 1}]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-date --view ids", "ids", "[\"m4\", \"m8\", \"m1\", \"m5\", \"m6\", \"m2\", \"m3\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-clock --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m5\", \"m4\", \"m8\", \"m6\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-iso-day --view ids", "ids", "[\"m8\", \"m6\", \"m1\", \"m4\", \"m2\", \"m3\", \"m5\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-minute-of-week --view ids", "ids", "[\"m8\", \"m6\", \"m1\", \"m4\", \"m2\", \"m3\", \"m5\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-ordinal --view ids", "ids", "[\"m1\", \"m4\", \"m5\", \"m6\", \"m2\", \"m3\", \"m8\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-month --view ids", "ids", "[\"m1\", \"m4\", \"m5\", \"m6\", \"m2\", \"m3\", \"m8\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-day --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m5\", \"m6\", \"m8\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-iso-week --view ids", "ids", "[\"m1\", \"m8\", \"m4\", \"m5\", \"m6\", \"m2\", \"m3\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-offset --view ids", "ids", "[\"m1\", \"m3\", \"m4\", \"m8\", \"m2\", \"m5\", \"m6\", \"m7\"]"},
		{"search messages --calendar-zone Europe/Athens --sort cal-weekday-index --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m5\", \"m6\", \"m8\", \"m7\"]"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != calendarState {
		t.Fatal("read changed local state", err)
	}
}
