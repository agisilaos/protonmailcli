package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const sampleMail = `{
 "messages":{
  "m_a":{"id":"m_a","draftId":"d_1","subject":"Zulu","from":"z@example.invalid","to":["z@example.invalid","dev@partner.invalid","z@example.invalid"],"body":"Hello\nworld","sentAt":"2026-03-02T12:00:00Z","tags":["work","project-a"]},
  "m_b":{"id":"m_b","subject":"Alpha","from":"a@example.invalid","to":["dev@partner.invalid"],"body":"Hi","sentAt":"2026-02-01T01:00:00Z","tags":["work"]}
 },
 "drafts":{
  "d_a":{"id":"d_a","subject":"Notes","body":"Review\n  this","to":["team@example.invalid"],"createdAt":"2026-03-01T12:00:00Z","sentAt":"2026-03-02T12:00:00Z","updatedAt":"2026-03-03T12:00:00Z"},
  "d_b":{"id":"d_b","subject":"Other","createdAt":"2026-02-01T01:00:00Z","updatedAt":"2026-02-01T01:00:00Z"}
 },
 "filters":{
  "f_1":{"id":"f_1","name":"Billing","contains":"Invoice","addTag":"finance","createdAt":"2026-03-01T00:00:00Z"},
  "f_2":{"id":"f_2","name":"Work","contains":"Deadline","addTag":"urgent","createdAt":"2026-02-01T00:00:00Z"}
 },
 "tags":{"urgent":"t1","project-a":"t2"},
 "auth":{"username":"after@example.invalid","loggedIn":true}
}`

func viewFixture(t *testing.T) regressionCLI {
	t.Helper()
	c := newRegressionCLI(t)
	if err := os.MkdirAll(filepath.Dir(c.state), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.state, []byte(sampleMail), 0600); err != nil {
		t.Fatal(err)
	}
	return c
}

func viewServer() *workflowServer {
	return &workflowServer{boxes: []string{"Work/Team", "Ideas", "Archive"}, searchUIDs: "41 95",
		raw: "From: Alex <alerts+eu@example.invalid>\r\nTo: team@example.invalid, support+blue@partner.invalid, alerts+eu@example.invalid\r\n" +
			"Subject: Invoice INV-57\r\nDate: Mon, 02 Mar 2026 14:00:00 +0200\r\nMessage-ID: <child@example.invalid>\r\n" +
			"In-Reply-To: <root@example.invalid>\r\nReferences: <root@example.invalid>\r\n\r\nref-123 venue https://example.invalid/\r\n> quote",
		rawByUID:   map[string]string{"95": "X-Empty: yes\r\n\r\n"},
		flagsByUID: map[string]string{"41": "\\Flagged \\Answered \\Seen \\Deleted \\Draft work"},
	}
}

func checkJSONPath(t *testing.T, data map[string]any, path, want string) {
	t.Helper()
	var got, expected any = data, nil
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.Split(path, ".") {
		switch v := got.(type) {
		case map[string]any:
			got = v[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				t.Fatalf("missing %s in %v", path, data)
			}
			got = v[i]
		default:
			t.Fatalf("missing %s in %v", path, data)
		}
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("%s = %v, want %s in %v", path, got, want, data)
	}
}

func TestMailViews(t *testing.T) {
	const local, bridge = "local", "imap"
	c := viewFixture(t)
	srv := viewServer()
	prefix := imapCommandArgs(t, newWorkflowServer(t, srv))
	cases := []struct{ backend, command, path, want string }{
		{bridge, "search messages --match from-is=alerts+eu@example.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match to-is=team@example.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match participant=alerts+eu@example.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match from-domain=example.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match to-domain=partner.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match subject=invoice --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match from-name=Alex --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match plus-to --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match body=VENUE --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match subject-regex=INV-[0-9]+ --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match body-regex=ref-[0-9]+ --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match from-regex=^alerts[+] --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match to-regex=^support[+] --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match tag=work --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match self-copy --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search messages --match draft-id=d_1 --view ids", "ids", `["m_a"]`},
		{bridge, "search messages --match message-id=<child@example.invalid> --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match in-reply-to=<root@example.invalid> --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match references=<root@example.invalid> --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match has-link --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match flagged --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match answered --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match seen --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match deleted --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match draft --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match reply --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match missing-message-id --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match no-subject --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match no-body --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match no-from --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match max-line-over=15 --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search messages --match duplicate-to --view ids", "ids", `["m_a"]`},
		{bridge, "search messages --match multi-domain --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search messages --match tag-regex=^project- --view ids", "ids", `["m_a"]`},
		{local, "search messages --match min-tags=2 --view ids", "ids", `["m_a"]`},
		{local, "search drafts --match changed-after-send --view ids", "ids", `["d_a"]`},
		{local, "search drafts --match updated-since=2026-03-01 --view ids", "ids", `["d_a"]`},
		{local, "search drafts --match edited --view ids", "ids", `["d_a"]`},
		{bridge, "search messages --match undated --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match external --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match min-to=3 --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match max-to=1 --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match min-bytes=15 --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match max-bytes=2 --view ids", "ids", `["imap:INBOX:95"]`},
		{bridge, "search messages --match weekday=monday --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match date-since=2026-03-02T12:00:00Z --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match date-before=2026-03-02T18:00:00Z --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search drafts --match updated-before=2026-03-01 --view ids", "ids", `["d_b"]`},
		{bridge, "search messages --match uid-max=90 --view ids", "ids", `["imap:INBOX:41"]`},
		{bridge, "search messages --match min-lines=2 --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search drafts --match sent-since=2026-03-01 --view ids", "ids", `["d_a"]`},
		{bridge, "search messages --match quoted --view ids", "ids", `["imap:INBOX:41"]`},
		{local, "search messages --sort date --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort subject --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort from --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort to --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort recipients --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort bytes --view ids", "ids", `["m_b","m_a"]`},
		{local, "search messages --sort tags --view ids", "ids", `["m_b","m_a"]`},
		{local, "draft list --sort updated --view ids", "ids", `["d_b","d_a"]`},
		{bridge, "message get --message-id 41 --view domains", "rows.0.toDomains", `["example.invalid","partner.invalid"]`},
		{local, "draft get --draft-id d_a --view envelope", "rows.0", `{"id":"d_a","date":"2026-03-01T12:00:00Z","subject":"Notes","to":["team@example.invalid"]}`},
		{local, "message get --message-id m_a --view lines", "rows.0.lines", `["Hello","world"]`},
		{local, "search drafts --view snippet", "rows.0.snippet", `"Review this"`},
		{bridge, "search messages --match flagged --view full", "rows.0.message-id", `"<child@example.invalid>"`},
		{bridge, "draft get --draft-id 41 --view thread", "rows.0.in-reply-to", `"<root@example.invalid>"`},
		{local, "message get --message-id m_a --view addresses", "rows.0.to", `["z@example.invalid","dev@partner.invalid"]`},
		{bridge, "draft list --view flags --match flagged", "rows.0.tags", `["work"]`},
		{local, "message get --message-id m_a --view metrics", "rows.0", `{"id":"m_a","bytes":11,"characters":11,"lines":2,"recipients":3}`},
		{local, "draft list --fields id,subject", "rows.0", `{"id":"d_a","subject":"Notes"}`},
		{local, "search messages --report contacts", "groups.0", `{"key":"dev@partner.invalid","count":2}`},
		{local, "search messages --report summary", "summary", `{"bytes":13,"recipients":4,"missingSubject":0,"undated":0,"earliest":"2026-02-01T01:00:00Z","latest":"2026-03-02T12:00:00Z"}`},
		{local, "search messages --report from", "groups.0", `{"key":"a@example.invalid","count":1}`},
		{local, "search messages --report to", "groups.0", `{"key":"dev@partner.invalid","count":2}`},
		{local, "search messages --report from-domain", "groups.0", `{"key":"example.invalid","count":2}`},
		{local, "search messages --report to-domain", "groups.0", `{"key":"partner.invalid","count":2}`},
		{local, "search messages --report tag", "groups.0", `{"key":"work","count":2}`},
		{local, "search messages --report subject", "groups.0", `{"key":"Alpha","count":1}`},
		{local, "search messages --report day", "groups.0", `{"key":"2026-02-01","count":1}`},
		{local, "search messages --report month", "groups.0", `{"key":"2026-02","count":1}`},
		{local, "search messages --report weekday", "groups.0", `{"key":"Monday","count":1}`},
		{local, "search messages --report hour", "groups.0", `{"key":"01","count":1}`},
		{bridge, "search messages --report flag", "groups.0", `{"key":"\\answered","count":1}`},
		{local, "search messages --report tag --top 1", "groups", `[{"key":"work","count":2}]`},
		{local, "search messages --report to --min-count 2", "groups", `[{"key":"dev@partner.invalid","count":2}]`},
		{local, "draft list --limit 1 --cursor 1", "rows.0.id", `"d_b"`},
		{local, "search messages --report route", "groups.0", `{"key":"example.invalid → partner.invalid","count":2}`},
		{bridge, "search messages --report thread", "groups", `[{"key":"<root@example.invalid>","count":1}]`},
		{bridge, "mailbox list --query team", "mailboxes.0.name", `"Work/Team"`},
		{bridge, "mailbox list --kind custom", "count", `2`},
		{bridge, "mailbox list --prefix Work/", "count", `1`},
		{bridge, "mailbox list --sort name", "mailboxes.0.name", `"Archive"`},
		{local, "tag list --query urgent", "tags", `["urgent"]`},
		{local, "tag list --prefix project-", "tags", `["project-a"]`},
		{local, "filter list --query billing", "filters.0.id", `"f_1"`},
		{local, "filter list --add-tag finance", "filters.0.id", `"f_1"`},
		{local, "filter list --contains invoice", "filters.0.id", `"f_1"`},
		{local, "filter list --sort created", "filters.0.id", `"f_2"`},
		{local, "bridge account list --query after", "accounts.0.username", `"after@example.invalid"`},
		{local, "bridge account list --active", "accounts", `[{"username":"after@example.invalid","active":true}]`},
	}
	for _, tc := range cases {
		t.Run(tc.command, func(t *testing.T) {
			args := strings.Fields(tc.command)
			var code int
			var out string
			if tc.backend == local {
				t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
				t.Setenv("PMAIL_SMTP_PASSWORD", "")
				code, out = c.run("", args...)
			} else {
				code, out = runWorkflow(t, append(prefix, args...), "")
			}
			if code != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
			data := regressionData(t, out)
			checkJSONPath(t, data, tc.path, tc.want)
		})
	}
	raw, err := os.ReadFile(c.state)
	if err != nil || string(raw) != sampleMail {
		t.Fatal("local state changed", err)
	}
	commands, _ := srv.snapshot()
	for _, line := range commands {
		if strings.Contains(line, " UID FETCH ") && !strings.Contains(line, " BODY.PEEK[]") || strings.Contains(line, " STORE ") || strings.Contains(line, " SELECT ") {
			t.Fatalf("unexpected read command %s", line)
		}
	}
}
