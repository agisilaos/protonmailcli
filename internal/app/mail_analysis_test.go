package app

import (
	"os"
	"strings"
	"testing"
)

const analysisState = `{
  "messages": {
    "m_a": {
      "subject": "Re: Fwd: Alpha-7",
      "body": "Review now?\r\n\r\n- check\n> earlier\n\u0060\u0060\u0060go\n-- \nZoë",
      "to": [
        "qa+eu@us.lab.invalid",
        "Ops <ops@demo.invalid>",
        "QA+EU@us.lab.invalid"
      ],
      "tags": [
        "Work",
        "case-red",
        "WORK"
      ],
      "sentAt": "2026-01-03T01:15:00+02:00",
      "id": "m_a",
      "from": "Zoe <team@us.lab.invalid>"
    },
    "m_b": {
      "subject": "Fwd:Zed",
      "body": "Hi",
      "to": [
        "qa@lab.invalid"
      ],
      "tags": [
        "work"
      ],
      "sentAt": "2026-01-04T06:00:00Z",
      "id": "m_b",
      "from": "Al <dev@demo.invalid>"
    },
    "m_c": {
      "subject": "",
      "body": "",
      "id": "m_c",
      "from": "a@a.invalid"
    }
  },
  "auth": {
    "loggedIn": true,
    "username": "test@example.invalid"
  }
}`

func TestMailAnalysis(t *testing.T) {
	c := viewFixture(t)
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	t.Setenv("PMAIL_SMTP_PASSWORD", "")
	if err := os.WriteFile(c.state, []byte(analysisState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"search messages --match subject-is=fwd:zed --view ids", "ids", "[\"m_b\"]"},
		{"search messages --match subject-prefix=re: --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match subject-suffix=-7 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match topic-is=alpha-7 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match reply-subject --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match forward-subject --view ids", "ids", "[\"m_b\"]"},
		{"search messages --match subject-over=10 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match body-prefix=review --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match body-suffix=zoë --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match word=CHECK --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match min-words=3 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match max-words=1 --view ids", "ids", "[\"m_b\", \"m_c\"]"},
		{"search messages --match max-lines=1 --view ids", "ids", "[\"m_b\", \"m_c\"]"},
		{"search messages --match has-signature --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match has-question --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match has-list --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match has-code --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match all-to-domain=lab.invalid --view ids", "ids", "[\"m_b\"]"},
		{"search messages --match to-local=QA --view ids", "ids", "[\"m_b\"]"},
		{"search messages --match to-domain-tree=lab.invalid --view ids", "ids", "[\"m_a\", \"m_b\"]"},
		{"search messages --match min-domains=2 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match max-tags=1 --view ids", "ids", "[\"m_b\", \"m_c\"]"},
		{"search messages --match tag-prefix=CASE- --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match from-local=team --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match from-domain-tree=lab.invalid --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match named-sender --view ids", "ids", "[\"m_a\", \"m_b\"]"},
		{"search messages --match date-on=2026-01-02 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match weekend --view ids", "ids", "[\"m_b\"]"},
		{"search messages --match hour-range=22-24 --view ids", "ids", "[\"m_a\"]"},
		{"search messages --match subject-number --view ids", "ids", "[\"m_a\"]"},
		{"search messages --fields id,topic", "rows.0.topic", "\"Alpha-7\""},
		{"search messages --fields id,subject-length", "rows.0.subject-length", "16"},
		{"search messages --fields id,snippet", "rows.0.snippet", "\"Review now? - check > earlier ```go -- Zoë\""},
		{"search messages --fields id,first-line", "rows.0.first-line", "\"Review now?\""},
		{"search messages --fields id,last-line", "rows.0.last-line", "\"Zoë\""},
		{"search messages --fields id,words", "rows.0.words", "9"},
		{"search messages --fields id,lines", "rows.0.lines", "7"},
		{"search messages --fields id,bytes", "rows.0.bytes", "47"},
		{"search messages --fields id,characters", "rows.0.characters", "46"},
		{"search messages --fields id,longest-line", "rows.0.longest-line", "11"},
		{"search messages --fields id,blank-lines", "rows.0.blank-lines", "1"},
		{"search messages --fields id,quoted-lines", "rows.0.quoted-lines", "1"},
		{"search messages --fields id,distinct-to", "rows.0.distinct-to", "2"},
		{"search messages --fields id,to-domains", "rows.0.to-domains", "[\"us.lab.invalid\", \"demo.invalid\"]"},
		{"search messages --fields id,domain-count", "rows.0.domain-count", "2"},
		{"search messages --fields id,tag-count", "rows.0.tag-count", "2"},
		{"search messages --fields id,sender-local", "rows.0.sender-local", "\"team\""},
		{"search messages --fields id,sender-name", "rows.0.sender-name", "\"Zoe\""},
		{"search messages --fields id,sender-domain", "rows.0.sender-domain", "\"us.lab.invalid\""},
		{"search messages --fields id,date-day", "rows.0.date-day", "\"2026-01-02\""},
		{"search messages --fields id,date-hour", "rows.0.date-hour", "\"23\""},
		{"search messages --fields id,weekday", "rows.0.weekday", "\"Friday\""},
		{"search messages --fields id,iso-week", "rows.0.iso-week", "\"2026-W01\""},
		{"search messages --fields id,quarter", "rows.0.quarter", "\"2026-Q1\""},
		{"search messages --fields id,unix", "rows.0.unix", "1767395700"},
		{"search messages --sort topic --view ids", "ids", "[\"m_c\", \"m_a\", \"m_b\"]"},
		{"search messages --sort subject-length --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort words --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort lines --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort characters --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort longest-line --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort blank-lines --view ids", "ids", "[\"m_b\", \"m_c\", \"m_a\"]"},
		{"search messages --sort quoted-lines --view ids", "ids", "[\"m_b\", \"m_c\", \"m_a\"]"},
		{"search messages --sort distinct-to --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort domain-count --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort sender-name --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort sender-domain --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --sort -weekday --view ids", "ids", "[\"m_b\", \"m_a\", \"m_c\"]"},
		{"search messages --sort hour --view ids", "ids", "[\"m_b\", \"m_a\", \"m_c\"]"},
		{"search messages --sort first-line --view ids", "ids", "[\"m_c\", \"m_b\", \"m_a\"]"},
		{"search messages --report topic --match reply-subject", "groups.0.key", "\"alpha-7\""},
		{"search messages --report subject-kind --match reply-subject", "groups.0.key", "\"reply\""},
		{"search messages --report subject-length-band --match reply-subject", "groups.0.key", "\"1-40\""},
		{"search messages --report word-band --match reply-subject", "groups.0.key", "\"1-50\""},
		{"search messages --report size-band --match reply-subject", "groups.0.key", "\"1-1024\""},
		{"search messages --report line-band --match reply-subject", "groups.0.key", "\"6-20\""},
		{"search messages --report quote-status --match reply-subject", "groups.0.key", "\"quoted\""},
		{"search messages --report recipient-count --match reply-subject", "groups.0.key", "\"3\""},
		{"search messages --report domain-count --match reply-subject", "groups.0.key", "\"2\""},
		{"search messages --report tag-count --match reply-subject", "groups.0.key", "\"2\""},
		{"search messages --report tag-status --match reply-subject", "groups.0.key", "\"tagged\""},
		{"search messages --report sender-name --match reply-subject", "groups.0.key", "\"zoe\""},
		{"search messages --report sender-local --match reply-subject", "groups.0.key", "\"team\""},
		{"search messages --report recipient-local --match reply-subject", "groups.0.key", "\"ops\""},
		{"search messages --report year --match reply-subject", "groups.0.key", "\"2026\""},
		{"search messages --report quarter --match reply-subject", "groups.0.key", "\"2026-Q1\""},
		{"search messages --report iso-week --match reply-subject", "groups.0.key", "\"2026-W01\""},
		{"search messages --report month-day --match reply-subject", "groups.0.key", "\"02\""},
		{"search messages --report day-kind --match reply-subject", "groups.0.key", "\"weekday\""},
		{"search messages --report weekday-hour --match reply-subject", "groups.0.key", "\"Friday 23\""},
		{"search messages --report tag --max-count 1", "groups", "[{\"key\": \"case-red\", \"count\": 1}]"},
		{"search messages --report tag --group-order key --top 1", "groups.0.key", "\"case-red\""},
		{"search messages --report tag --group-fields bytes", "groups.0.bytes", "49"},
		{"search messages --report tag --group-fields words", "groups.0.words", "10"},
		{"search messages --report tag --group-fields recipients", "groups.0.recipients", "4"},
		{"search messages --report tag --group-fields first", "groups.0.first", "\"2026-01-02T23:15:00Z\""},
		{"search messages --report tag --group-fields last", "groups.0.last", "\"2026-01-04T06:00:00Z\""},
		{"search messages --report tag --group-fields max-bytes", "groups.0.max-bytes", "47"},
		{"search messages --report tag --group-fields quoted-lines", "groups.0.quoted-lines", "1"},
		{"search messages --report subject-kind --group-order key --group-fields missing-subject", "groups.0.missing-subject", "1"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if raw, err := os.ReadFile(c.state); err != nil || string(raw) != analysisState {
		t.Fatal("state changed", err)
	}
}

func TestMailAnalysisBridge(t *testing.T) {
	srv := viewServer()
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ command, path, want string }{
		{"search messages --match from-domain-tree=example.invalid --match hour-range=12-13 --fields sender-local,quoted-lines", "rows", `[{"sender-local":"alerts+eu","quoted-lines":1}]`},
		{"draft list --report to-domain --group-order key --group-fields recipients,first", "groups", `[{"key":"example.invalid","count":1,"recipients":3,"first":"2026-03-02T12:00:00Z"},{"key":"partner.invalid","count":1,"recipients":3,"first":"2026-03-02T12:00:00Z"}]`},
		{"search drafts --sort -weekday --fields uid,unix --limit 1 --cursor 1", "rows", `[{"uid":"95","unix":null}]`},
		{"search messages --any subject-number --any weekend --exclude all-to-domain=partner.invalid --report topic", "groups", `[{"key":"invoice inv-57","count":1}]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.command)...), "")
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	commands, _ := srv.snapshot()
	for _, line := range commands {
		if strings.Contains(line, " UID FETCH ") && !strings.Contains(line, " BODY.PEEK[]") || strings.Contains(line, " STORE ") || strings.Contains(line, " SELECT ") {
			t.Fatal(line)
		}
	}
}

func TestMailAnalysisCompatibility(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ command, path, want string }{
		{"draft get --draft-id d_a --fields topic,words", "rows", `[{"topic":"Notes","words":2}]`},
		{"message get --message-id m_b --view full", "rows", `[{"id":"m_b","from":"a@example.invalid","subject":"Alpha","body":"Hi","to":["dev@partner.invalid"],"date":"2026-02-01T01:00:00Z","tags":["work"],"draft-id":""}]`},
		{"draft list --match all-to-domain=example.invalid --view ids", "ids", `["d_a"]`},
		{"search drafts --report tag --group-fields first,last", "groups", `[]`},
		{"search messages --report tag --min-count 2 --max-count 2 --group-fields words,bytes,recipients", "groups", `[{"key":"work","count":2,"words":3,"bytes":13,"recipients":4}]`},
	} {
		code, out := c.run("", strings.Fields(tc.command)...)
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}
