package app

import (
	"os"
	"strings"
	"testing"
)

func TestWebLinkValidation(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, cmd := range []string{
			"search messages --link-match ip",
			"draft list --view links --link-match invalid",
			"draft list --view links --link-match http=yes",
			"draft list --view links --link-any host=",
			"draft list --view links --link-exclude regex=[",
			"draft list --view links --link-offset 2147483648",
			"draft list --view links --link-limit 0",
			"draft list --view links --link-limit 501",
			"draft list --view links --link-limit 2 --link-limit 3",
			"draft list --view links --link-sort -",
			"draft list --view links --link-fields host,host",
			"draft list --view links --link-fields host,other",
			"draft list --view links --link-count --link-offset 0",
			"draft list --view links --link-count --link-fields host",
			"draft list --view links --link-count=invalid",
			"draft list --view links --link-unique other",
			"message get --view links --link-match port=65536",
			"draft get --view links --link-match param=x",
			"search drafts --match has-url=line=0",
			"search messages --match has-url=other=x",
		} {
			args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
			code, out := runWorkflow(t, args, "")
			if code != 2 || !strings.Contains(out, "validation_error") {
				t.Fatal(local, cmd, code, out)
			}
		}
	}
}

func TestWebLinkComposition(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{

		{"draft list --view links", "rows.0.links", "[]"},
		{"draft get --draft-id d_a --view links --link-count", "rows.0.matches", "0"},
		{"search drafts --match has-url=http --report count", "total", "0"},
	} {
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	if err := os.WriteFile(c.state, []byte(linkState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, path, want string }{

		{"--view links --link-limit 2", "rows.0.nextLinkOffset", "2"},
		{"--view links --link-offset 2147483647 --link-sort host", "rows.0.links", "[]"},
		{"--view links --link-offset 1 --link-limit 1", "rows.0.links", `[{"line":3,"host":"192.0.2.1"}]`},
		{"--view links --link-match http --link-match https", "rows.0.links", "[]"},
		{"--view links --link-match host=docs.example.invalid --link-unique base --link-sort=-position --link-fields position", "rows.0.links", `[{"position":5},{"position":1}]`},
		{"--match has-url=http --match has-url=https --report count", "total", "1"},
	} {
		code, out := c.run("", strings.Fields("search messages "+tc.args)...)
		if code != 0 {
			t.Fatal(tc.args, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestWebLinkBridge(t *testing.T) {
	srv := viewServer()
	srv.raw = "From: Alex <alerts@example.invalid>\r\nTo: team@example.invalid\r\nSubject: Plan\r\n\r\nhttps://sample.invalid/read\r\n> http://other.invalid"
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{

		{"search messages --match has-url=host=sample.invalid --view ids", "ids", `["imap:INBOX:41"]`},
		{"search drafts --match has-url=quoted --report count", "total", "1"},
		{"draft list --match has-url=https --view links --link-match https", "rows.0.links", `[{"host":"sample.invalid","line":1}]`},
		{"search messages --match has-url=https --view links --link-exclude quoted --link-fields path", "rows.0.links", `[{"path":"/read"}]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd)...), "")
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	cmds, _ := srv.snapshot()
	transcript := strings.Join(cmds, "\n")
	if !strings.Contains(transcript, "BODY.PEEK[]") || strings.Contains(transcript, "sample.invalid") {
		t.Fatal(transcript)
	}
}
