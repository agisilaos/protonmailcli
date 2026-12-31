package app

import (
	"strings"
	"testing"
)

func TestInsightValidation(t *testing.T) {
	for _, cmd := range []string{
		"search messages --report tag --group-order max-words",
		"search messages --report tag --group-fields first --group-order first",
		"draft list --report tag --group-fields last --group-order last",
		"search drafts --report tag --group-fields topics,topics",
		"search drafts --report count --group-fields lines",
		"search messages --match todo-line=yes",
		"draft list --match placeholder=1",
	} {
		args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
		code, out := runWorkflow(t, args, "")
		if code != 2 || !strings.Contains(out, "validation_error") {
			t.Fatal(cmd, code, out)
		}
	}
}

func TestInsightComposition(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{
		{"draft list --match no-to --fields minute-of-day,first-token", "rows", `[{"minute-of-day":60,"first-token":""}]`},
		{"draft get --draft-id d_a --fields last-unquoted,prefix-chain", "rows", `[{"last-unquoted":"this","prefix-chain":[]}]`},
		{"search drafts --report week-start --group-fields paragraphs --group-order paragraphs --top 1", "groups", `[{"key":"2026-02-23","paragraphs":1,"count":1}]`},
		{"search messages --report tag --group-fields topics,active-months,min-bytes --group-order min-bytes", "groups", `[{"key":"project-a","count":1,"topics":1,"active-months":1,"min-bytes":11},{"key":"work","count":2,"topics":2,"active-months":2,"min-bytes":2}]`},
		{"search messages --report to-domain --group-fields lines,bytes --group-order bytes --top 1", "groups", `[{"key":"partner.invalid","count":2,"lines":3,"bytes":13}]`},
		{"search messages --report tag --group-fields max-lines --group-order max-lines", "groups.0.key", `"project-a"`},
		{"search messages --report tag --group-fields max-lines --min-count 2 --group-order max-lines", "groups.0.key", `"work"`},
	} {
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestInsightBridge(t *testing.T) {
	srv := viewServer()
	srv.raw = "From: Alex <alerts+eu@example.invalid>\r\nTo: team@example.invalid, support@example.invalid\r\nSubject: [Ops] Status\r\nDate: Mon, 02 Mar 2026 14:00:00 +0200\r\n\r\nHi"
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --match same-domain-list --fields to-locals", "rows", `[{"to-locals":["team","support"]}]`},
		{"search messages --match same-domain-list --report first-to-domain --group-fields topics,active-days --group-order topics", "groups", `[{"key":"example.invalid","count":1,"topics":1,"active-days":1}]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd)...), "")
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	cmds, _ := srv.snapshot()
	if !strings.Contains(strings.Join(cmds, "\n"), "BODY.PEEK[]") {
		t.Fatal(cmds)
	}
}

func TestInsightUnparsedRecipients(t *testing.T) {
	srv := viewServer()
	srv.raw = "From: Alex <alerts@example.invalid>\r\nTo: bad address\r\nSubject: Broken\r\n\r\nHi"
	// UID 95 in the fixture has no To header at all.
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --report audience --group-fields missing-to", "groups", `[{"key":"none","count":1,"missing-to":1},{"key":"unparsed","count":1,"missing-to":0}]`},
		{"search messages --match no-to --view ids", "ids", `["imap:INBOX:95"]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd)...), "")
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}
