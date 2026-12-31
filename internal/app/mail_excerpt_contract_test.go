package app

import (
	"os"
	"strings"
	"testing"
)

func TestExcerptValidation(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, cmd := range []string{
			"search messages --line-match question",
			"draft list --view lines --line-count",
			"search messages --match has-line=at=0",
			"search drafts --view excerpts --line-match regex=[",
			"message get --view excerpts --line-match blank=yes",
			"draft get --view excerpts --line-match contains=",
			"draft list --view excerpts --line-any missing",
			"draft list --view excerpts --line-before 101",
			"draft list --view excerpts --line-after -1",
			"draft list --view excerpts --line-offset 2147483648",
			"draft list --view excerpts --line-limit 0",
			"draft list --view excerpts --line-limit 501",
			"draft list --view excerpts --line-limit 2 --line-limit 3",
			"draft list --view excerpts --line-sort -",
			"draft list --view excerpts --line-fields text,text",
			"draft list --view excerpts --line-fields text,unknown",
			"draft list --view excerpts --line-count --line-fields number",
			"draft list --view excerpts --line-count --line-offset 0",
			"draft list --view excerpts --line-match range=5-3",
			"draft list --view excerpts --line-match depth=-1",
			"draft list --view excerpts --line-unique=invalid",
		} {
			args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
			code, out := runWorkflow(t, args, "")
			if code != 2 || !strings.Contains(out, "validation_error") {
				t.Fatal(local, cmd, code, out)
			}
		}
	}
}

func TestExcerptComposition(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{
		{"draft list --view excerpts --line-match first", "rows.1.excerpts", "[]"},
		{"draft get --draft-id d_a --view excerpts --line-match last", "rows.0.excerpts", `[{"number":2,"text":"  this"}]`},
		{"search drafts --match has-line=word=review --report count", "total", "1"},
	} {
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	if err := os.WriteFile(c.state, []byte(excerptState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, path, want string }{
		{"--view excerpts --line-match question --line-after 2 --line-before 2 --line-exclude quoted --line-fields number", "rows.0.excerpts", `[{"number":1},{"number":2},{"number":3},{"number":4},{"number":5}]`},
		{"--view excerpts --line-match at=9 --line-after 3 --line-exclude quoted --line-fields number", "rows.0.excerpts", `[{"number":9}]`},
		{"--view excerpts --line-match bullet --line-after 1 --line-before 1 --line-count", "rows.0", `{"id":"m1","matches":3,"selected":5}`},
		{"--view excerpts --line-match question --line-limit 1", "rows.0.nextLineOffset", "1"},
		{"--view excerpts --line-match question --line-limit 1 --line-offset 1", "rows.0.excerpts", `[{"number":10,"text":"> Prior?"}]`},
		{"--view excerpts --line-match question --line-count", "rows.1", `{"id":"m2","matches":0,"selected":0}`},
		{"--view excerpts --line-offset 2147483647", "rows.0.excerpts", "[]"},
		{"--exclude has-line=question --limit 1 --view ids", "ids", `["m2"]`},
		{"--match has-line=question --match has-line=unchecked --view excerpts --line-match question --line-match unchecked", "rows.0.excerpts", "[]"},
		{"--any has-line=question --any has-line=word=OK --cluster-by topic --keep largest --report count", "total", "2"},
	} {
		code, out := c.run("", strings.Fields("search messages "+tc.args)...)
		if code != 0 {
			t.Fatal(tc.args, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestExcerptBridge(t *testing.T) {
	srv := viewServer()
	srv.raw = "From: Alex <alerts@example.invalid>\r\nTo: team@example.invalid\r\nSubject: Plan\r\n\r\nCan we?\r\n> Hidden?\r\n- [ ] Ship"
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, tc := range []struct{ cmd, path, want string }{
		{"search messages --match has-line=unchecked --view ids", "ids", `["imap:INBOX:41"]`},
		{"search drafts --match has-line=todo --report count", "total", "0"},
		{"draft list --match has-line=question --view excerpts --line-match unchecked --line-fields item", "rows.0.excerpts", `[{"item":"Ship"}]`},
		{"search messages --match has-line=question --view excerpts --line-match question --line-exclude quoted --line-after 1", "rows.0.excerpts", `[{"number":1,"text":"Can we?"}]`},
	} {
		code, out := runWorkflow(t, append(args, strings.Fields(tc.cmd)...), "")
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
	cmds, _ := srv.snapshot()
	transcript := strings.Join(cmds, "\n")
	if !strings.Contains(transcript, "BODY.PEEK[]") || strings.Contains(transcript, "unchecked") {
		t.Fatal(transcript)
	}
}
