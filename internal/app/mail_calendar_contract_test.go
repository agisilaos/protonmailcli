package app

import (
	"os"
	"strings"
	"testing"
)

func TestCalendarValidation(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, cmd := range []string{
			"search messages --calendar-zone UTC",
			"search messages --cluster-by topic --cluster-match cal-weekend",
			"search drafts --view calendar --calendar-zone ./localtime",
			"draft list --view calendar --calendar-zone POSIX/UTC",
			"draft list --view calendar --calendar-zone LOCALTIME",
			"search messages --calendar-zone Local --view calendar",
			"draft list --view calendar --calendar-zone=",
			"draft list --calendar-zone UTC --calendar-zone UTC --fields cal-hour",
			"draft get --view calendar --calendar-zone Unknown/Nowhere",
			"message get --calendar-zone UTC --view full",
			"search drafts --view calendar --fields cal-hour",
			"search messages --match cal-date=2026-02-29",
			"search messages --match cal-since",
			"search messages --match cal-offset=-00:00",
			"search messages --match cal-offset=+04:65",
			"search messages --match cal-offset=+00:05:00",
			"search messages --match cal-offset=",
			"search messages --match cal-weekday=Tue",
			"search messages --match cal-daypart=early",
			"search messages --match cal-window=11:22-11:22",
			"search messages --match cal-window=03:00-24:00",
			"search messages --match cal-clock=3:00",
			"search messages --match cal-month=0",
			"search messages --match cal-weekend=false",
			"search messages --any cal-hour=24",
			"search messages --exclude cal-iso-period=2025-W53",
			"search messages --match cal-iso-week=0",
			"search messages --match cal-weekday-index=6",
		} {
			args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
			code, out := runWorkflow(t, args, "")
			if code != 2 || !strings.Contains(out, "validation_error") {
				t.Fatal(local, cmd, code, out)
			}
		}
	}
}

func TestCalendarComposition(t *testing.T) {
	c := viewFixture(t)
	check := func(cmd, path, want string) {
		t.Helper()
		code, out := c.run("", strings.Fields(cmd)...)
		if code != 0 {
			t.Fatal(cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), path, want)
	}
	check("draft get --draft-id d_a --fields cal-source,cal-date", "rows", `[{"cal-source":"createdAt","cal-date":"2026-03-01"}]`)
	check("draft list --calendar-zone Asia/Kathmandu --match cal-minute=45 --view calendar", "rows.0.cal-offset", `"+05:45"`)
	check("search drafts --calendar-zone America/New_York --match cal-date=2026-01-31 --report cal-month", "groups", `[{"key":"2026-01","count":1}]`)
	if err := os.WriteFile(c.state, []byte(calendarState), 0600); err != nil {
		t.Fatal(err)
	}
	check("message get --message-id m7 --fields cal-hour,cal-source,cal-zone", "rows", `[{"cal-hour":null,"cal-source":"sentAt","cal-zone":"UTC"}]`)
	check("message get --message-id m1 --calendar-zone Europe/Athens --fields date-day,cal-date", "rows", `[{"date-day":"2025-12-31","cal-date":"2026-01-01"}]`)
	check("search messages --match cal-weekend --report count", "calendarZone", `"UTC"`)
	const athens = "search messages --calendar-zone Europe/Athens "
	check(athens+"--match cal-date=2026-03-29 --match cal-window=03:00-04:00 --view ids", "ids", "[]")
	check(athens+"--match cal-window=03:30-04:10 --view ids", "ids", `["m2","m3"]`)
	check(athens+"--any cal-clock=03:30 --exclude cal-offset=+02:00 --view ids", "ids", `["m2"]`)
	check(athens+"--match cal-iso-period=2025-W01 --fields cal-year,cal-iso-year", "rows", `[{"cal-year":2024,"cal-iso-year":2025}]`)
	check(athens+"--report cal-date --group-match min=count:2", "groups", `[{"key":"2026-10-25","count":2}]`)
	check(athens+"--sort=-cal-date --view ids", "ids", `["m2","m3","m6","m5","m1","m8","m4","m7"]`)
	check(athens+"--sort=-cal-date --limit 2 --cursor 1 --view ids", "ids", `["m3","m6"]`)
	check(athens+"--exclude cal-weekend --view ids", "ids", `["m1","m4","m6","m7","m8"]`)
	check(athens+"--report cal-weekday", "total", "8")
}

func TestCalendarBridge(t *testing.T) {
	srv := viewServer()
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --match cal-hour=7 --fields cal-source,cal-clock", "rows", `[{"cal-source":"Date","cal-clock":"07:00:00"}]`},
		{"search drafts --report cal-date-hour", "groups", `[{"key":"2026-03-02 07-05:00","count":1}]`},
		{"draft list --sort=-cal-clock --view calendar", "rows.0.cal-source", `"Date"`},
		{"search messages --sort cal-clock --view ids", "ids", `["imap:INBOX:41","imap:INBOX:95"]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd+" --calendar-zone America/New_York")...), "")
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	cmds, _ := srv.snapshot()
	transcript := strings.Join(cmds, "\n")
	if !strings.Contains(transcript, "BODY.PEEK[]") || strings.Contains(transcript, "America/New_York") {
		t.Fatal(transcript)
	}
}
