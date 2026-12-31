package app

import (
	"os"
	"strings"
	"testing"
)

func TestClusterValidation(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	for _, cmd := range []string{
		"search messages --cluster-by=",
		"search messages --sort cluster",
		"search messages --cluster-by topic --cluster-match repeated --cluster-match repeated",
		"search messages --cluster-by kelp --cluster-by topic",
		"search messages --cluster-by topic --keep newest --keep oldest",
		"search messages --cluster-by topic --keep=",
		"search messages --cluster-by topic --cluster-match unknown",
		"search messages --cluster-match repeated",
		"search messages --fields cluster-count",
		"search messages --keep newest",
		"search drafts --cluster-by sender-topic",
		"draft list --cluster-by topic --cluster-match shared-sender",
		"draft list --cluster-by topic --fields cluster-senders",
		"draft get --draft-id d --fields cluster-count",
	} {
		args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
		code, out := runWorkflow(t, args, "")
		if code != 2 || !strings.Contains(out, "validation_error") {
			t.Fatal(cmd, code, out)
		}
	}
}

func TestClusterComposition(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{
		{"draft list --cluster-by body --view ids", "unclustered", "1"},
		{"draft list --cluster-by body --view ids", "ids", `["d_a"]`},
		{"search drafts --cluster-by year --keep newest --fields id,cluster-count", "rows", `[{"id":"d_a","cluster-count":2}]`},
	} {
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	if err := os.WriteFile(c.state, []byte(clusterState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, path, want string }{
		{"--match tag=work --cluster-by topic --keep newest --fields id,cluster-count", "rows", `[{"id":"m2","cluster-count":2},{"id":"m6","cluster-count":2}]`},
		{"--cluster-by topic --keep newest --report from-domain", "groups", `[{"key":"team.invalid","count":2},{"key":"lab.invalid","count":1}]`},
		{"--cluster-by topic --cluster-match repeated --cluster-match has-forward --report count", "total", "4"},
		{"--cluster-by topic --keep newest --view ids --sort=-date --limit 1 --cursor 1", "ids", `["m7"]`},
		{"--cluster-by topic --keep newest --view ids --sort=-date --limit 1 --cursor 1", "nextCursor", `"2"`},
		{"--cluster-by sender --keep newest --view ids --sort=-subject", "ids", `["m2","m4","m7"]`},
		{"--cluster-by sender --sort cluster --view ids", "ids", `["m1","m2","m5","m6","m3","m4","m7"]`},
		{"--cluster-by sender --sort=-cluster --view ids", "ids", `["m7","m3","m4","m1","m2","m5","m6"]`},
		{"--cluster-by topic-label --cluster-match repeated --report count", "clustered", "5"},
		{"--cluster-by topic-label --cluster-match repeated --report count", "unclustered", "2"},
	} {
		code, out := c.run("", strings.Fields("search messages "+tc.args)...)
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestClusterBridge(t *testing.T) {
	srv := viewServer()
	srv.rawByUID["95"] = "From: Bob <other@example.invalid>\r\nSubject: Re: Invoice INV-57\r\nDate: Mon, 02 Mar 2026 12:00:00 +0000\r\n\r\nHi"
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --cluster-by topic --keep newest --fields id,cluster-count,cluster-senders", "rows", `[{"id":"imap:INBOX:95","cluster-count":2,"cluster-senders":2}]`},
		{"search messages --since-id 50 --cluster-by topic --cluster-match repeated --report count", "total", "0"},
		{"search messages --cluster-by audience --view ids", "unclustered", "1"},
		{"search drafts --cluster-by sender-domain --cluster-match multiple-senders --keep smallest --report count", "total", "1"},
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
