package app

import (
	"strings"
	"testing"
)

func TestMailViewValidationBeforeConfig(t *testing.T) {
	for _, test := range []struct{ local, cmd string }{
		{"0", "search messages --match draft-id=d"},
		{"1", "draft list --match named-sender"},
		{"1", "draft get --fields sender-local"},
		{"1", "draft list --sort sender-domain"},
		{"1", "search drafts --report sender-name"},
		{"0", "search messages --group-fields bytes"},
		{"0", "search messages --report tag --group-fields words,words"},
		{"0", "search messages --report tag --group-fields="},
		{"0", "draft list --report count --group-order key"},
		{"1", "draft list --report day --group-order bad"},
		{"1", "draft list --report topic --max-count 0"},
		{"0", "draft list --report tag --min-count 3 --max-count 2"},
		{"1", "draft list --report summary --max-count 1"},
		{"0", "search messages --match date-on=2026-02-29"},
		{"0", "search messages --match hour-range=23-3"},
		{"0", "search messages --match hour-range=0-25"},
		{"1", "draft list --match to-domain-tree=.invalid"},
		{"1", "draft list --match subject-over=-1"},
		{"0", "search messages --match date-before=2026-03-01T10:00:00+00:60"},
		{"0", "search messages --match date-since=2026-03-01T10:00:00-24:00"},
		{"1", "draft list --match updated-before=2026-03-01T6:00:00Z"},
		{"0", "search messages --match subject-regex=["},
		{"0", "search messages --match missing-message-id=false"},
		{"0", "search drafts --match uid-max=4294967296"},
		{"0", "search messages --any weekday=foo"},
		{"0", "search messages --exclude date-before=not-a-date"},
		{"0", "search messages --view ids --cursor -1"},
		{"0", "draft list --view full --limit 501"},
		{"0", "draft list --report summary --cursor 0"},
		{"0", "draft get --fields id,id"},
		{"0", "message get --view envelope --fields id"},
		{"1", "draft list --match participant=foo"},
		{"1", "search messages --view thread"},
		{"1", "search drafts --match seen"},
		{"1", "draft get --fields uid"},
		{"1", "search drafts --match tag="},
		{"1", "search drafts --sort from"},
		{"1", "search messages --sort updated"},
		{"1", "search messages --match min-bytes=-1"},
		{"1", "search messages --limit 0"},
		{"1", "search messages --cursor invalid"},
		{"1", "draft list --report flag"},
		{"1", "draft list --report count --limit 1"},
		{"1", "draft list --report summary --top 1"},
		{"1", "draft list --min-count 1"},
		{"1", "draft list --report tag --min-count 0"},
		{"1", "draft list --report day --top -1"},
		{"1", "draft list --report day --sort subject"},
		{"1", "mailbox list --kind unknown"},
		{"1", "filter list --sort bogus"},
		{"1", "tag list --prefix="},
		{"1", "bridge account list --query="},
	} {
		t.Run(test.cmd, func(t *testing.T) {
			t.Setenv("PMAIL_USE_LOCAL_STATE", test.local)
			args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(test.cmd)...)
			code, out := runWorkflow(t, args, "")
			if code != 2 || !strings.Contains(out, "validation_error") {
				t.Fatalf("%d %s", code, out)
			}
		})
	}
}

func TestMailViewComposition(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{
		{"draft list --query review", "count", "1"},
		{"draft list --query review", "rows.0.id", `"d_a"`},
		{"draft list --query review --view ids", "ids", `["d_a"]`},
		{"search messages --match tag=work --match body=world --any subject=zulu --any no-subject --exclude no-body --view ids", "ids", `["m_a"]`},
		{"search messages --any no-body --any no-subject --view ids", "ids", "[]"},
		{"search messages --exclude subject=alpha --exclude subject=zulu --report tag", "groups", "[]"},
		{"search messages --sort=-bytes --limit 1 --view ids", "nextCursor", `"1"`},
		{"search messages --sort=-bytes --limit 1 --cursor 1 --view ids", "ids", `["m_b"]`},
		{"search messages --cursor 200 --view envelope", "rows", "[]"},
		{"search messages --query world --report count", "total", "1"},
		{"search messages --match date-before=2026-03-02T13:00:00+01:00 --view ids", "ids", `["m_b"]`},
		{"search messages --match to-domain=invalid --view ids", "ids", "[]"},
		{"search messages --match tag=wor --view ids", "ids", "[]"},
		{"message get --message-id m_a --fields id,subject", "rows.0", `{"id":"m_a","subject":"Zulu"}`},
		{"search messages --match body=world --limit 1", "rows.0", `{"date":"2026-03-02T12:00:00Z","id":"m_a","from":"z@example.invalid","subject":"Zulu","to":["z@example.invalid","dev@partner.invalid","z@example.invalid"]}`},
		{"filter list --query billing --contains deadline", "count", "0"},
		{"tag list --query project --prefix urgent", "count", "0"},
		{"bridge account list --active --query before", "count", "0"},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.cmd)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
}

func TestMailViewBridgePageBoundaries(t *testing.T) {
	srv := viewServer()
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --since-id 50 --report summary", "total", "1"},
		{"search drafts --since-id 100 --report count", "total", "0"},
		{"search messages --sort=-date --view ids --limit 1", "ids", `["imap:INBOX:41"]`},
		{"search messages --sort date --view ids --cursor 1", "ids", `["imap:INBOX:95"]`},
		{"search messages --match body=venue --limit 1 --view ids", "total", "1"},
		{"search messages --match body=venue --limit 1 --view ids", "ids", `["imap:INBOX:41"]`},
		{"search messages --mailbox Work/Team --match flagged --view ids", "ids", `["imap:Work/Team:41"]`},
		{"search messages --query topic --match body=venue --report summary", "total", "1"},
		{"tag list --prefix wo", "tags", `["work"]`},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd)...), "")
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	cmds, _ := srv.snapshot()
	transcript := strings.Join(cmds, "\n")
	if !strings.Contains(transcript, "UID SEARCH TEXT \"topic\"") || strings.Contains(transcript, "venue") || !strings.Contains(transcript, "BODY.PEEK[]") {
		t.Fatal(transcript)
	}
}

func TestMailViewQuotedRecipientDomain(t *testing.T) {
	server := &workflowServer{raw: "From: user@example.invalid\r\nTo: \"Crew A\"@partner.invalid\r\nSubject: test\r\n\r\nHello"}
	args := imapCommandArgs(t, newWorkflowServer(t, server))
	code, out := runWorkflow(t, append(args, "search", "messages", "--match", "external", "--view", "domains"), "")
	if code != 0 {
		t.Fatal(code, out)
	}
	checkJSONPath(t, regressionData(t, out), "rows.0.toDomains", `["partner.invalid"]`)
}

func TestMailViewRepeatedUIDsKeepFetchOrder(t *testing.T) {
	srv := &workflowServer{numberFetches: true, searchUIDs: "9 1 4 9 2 3 6 8 9 5 1 8 2 9 5 7 3 9 1 4"}
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, path := range []string{"search messages", "search drafts", "draft list"} {
		cmd := append(strings.Fields(path), "--fields", "uid,subject", "--limit", "3", "--cursor", "1")
		code, out := runWorkflow(t, append(args, cmd...), "")
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), "rows", `[{"uid":"9","subject":"row 4"},{"uid":"9","subject":"row 9"},{"uid":"9","subject":"row 14"}]`)
	}
}

func TestMailViewEmptyTags(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--body", "Example", "--to", "team@example.invalid", "--tag", "")
	if code != 0 {
		t.Fatal(code, out)
	}
	code, out = c.run("", "draft", "list", "--match", "min-tags=1", "--report", "count")
	if code != 0 {
		t.Fatal(code, out)
	}
	checkJSONPath(t, regressionData(t, out), "total", "0")
}
