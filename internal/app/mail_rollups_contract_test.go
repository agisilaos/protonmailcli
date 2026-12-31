package app

import (
	"strings"
	"testing"
)

func TestRollupValidation(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, cmd := range []string{
			"search messages --group-any key=x",
			"search messages --report summary --group-exclude key=x",
			"search drafts --report count --group-match min=count:1",
			"draft list --report tag --group-match min=urls:2",
			"draft list --report tag --group-match regex=[",
			"draft list --report tag --group-match key=",
			"draft list --report tag --group-any unknown=x",
			"draft list --report tag --group-fields first --group-match max=first:1",
			"draft list --report tag --group-match max=count:-1",
			"draft list --report tag --group-match eq=count:9223372036854775808",
			"draft list --report tag --group-match above=count",
			"draft list --report tag --group-match below=count:urls",
			"draft list --report tag --group-order asc:last",
			"draft list --report tag --group-order asc:urls",
			"draft list --report tag --group-order bad:count",
			"draft list --report tag --group-order asc:",
		} {
			args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(cmd)...)
			code, out := runWorkflow(t, args, "")
			if code != 2 || !strings.Contains(out, "validation_error") {
				t.Fatal(local, cmd, code, out)
			}
		}
	}
}

func TestRollupLocal(t *testing.T) {
	c := viewFixture(t)
	for _, tc := range []struct{ cmd, path, want string }{
		{"draft list --report open-tasks --group-match eq=count:2", "groups", `[{"key":"0","count":2}]`},
		{"search drafts --report task-status --group-exclude key=none", "groups", "[]"},
		{"search messages --report tag --group-match key=work --group-match min=count:2 --group-any key=other --group-any prefix=wo --group-exclude key=work", "groups", "[]"},
		{"search messages --report tag --group-match key=nothing", "total", "2"},
		{"search messages --report tag --group-match eq=count:2", "groups", `[{"key":"work","count":2}]`},
	} {
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestRollupBridge(t *testing.T) {
	srv := viewServer()
	srv.raw = "From: Alex <alerts@example.invalid>\r\nTo: team@example.invalid\r\nSubject: Plan\r\n\r\n- [ ] Review\r\nhttps://sample.invalid/a https://sample.invalid/a http://other.invalid"
	args := imapCommandArgs(t, newWorkflowServer(t, srv))
	for _, cmd := range []string{"search messages", "search drafts", "draft list"} {
		code, out := runWorkflow(t, append(args, strings.Fields(cmd+" --report url-host --group-match key=sample.invalid --group-fields line-unchecked,urls,url-repeats,url-http --group-any above=urls:count")...), "")
		if code != 0 {
			t.Fatal(cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), "groups", `[{"key":"sample.invalid","count":1,"urls":3,"line-unchecked":1,"url-repeats":1,"url-http":1}]`)
	}
	cmds, _ := srv.snapshot()
	transcript := strings.Join(cmds, "\n")
	if !strings.Contains(transcript, "BODY.PEEK[]") || strings.Contains(transcript, "sample.invalid") {
		t.Fatal(transcript)
	}
}
