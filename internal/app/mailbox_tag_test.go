package app

import (
	"strings"
	"testing"
)

func TestMailboxAndTagFlagValues(t *testing.T) {
	c := newRegressionCLI(t)
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"mailbox", "unknown"}, 2, "unknown mailbox action: unknown"},
		{[]string{"mailbox", "resolve", "--name", "inbox", "--name=drafts"}, 0, `"id":"drafts"`},
		{[]string{"mailbox", "resolve", "--name", "--help"}, 5, "not_found"},
		{[]string{"--dry-run", "tag", "create", "--name", "first", "--name", "--help"}, 0, `"name":"--help"`},
		{[]string{"tag", "add", "--message-id", "41"}, 5, "message not found"},
		{[]string{"tag", "remove", "--tag", "reviewed", "extra"}, 2, "unexpected arguments: extra"},
	} {
		code, out := c.run("", tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%q: exit=%d output=%s", tc.args, code, out)
		}
	}
}

func TestBridgeTagCreateStaysOffline(t *testing.T) {
	c := newRegressionCLI(t)
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	code, out := c.run("", "tag", "create", "--name=first", "--name", "  reviewed  ")
	if code != 0 || !strings.Contains(out, `"name":"  reviewed  "`) || !strings.Contains(out, `"changed":false`) {
		t.Fatalf("exit=%d output=%s", code, out)
	}
	code, out = c.run("", "tag", "create", "--name", "  ")
	if code != 2 || !strings.Contains(out, "--name required") {
		t.Fatalf("exit=%d output=%s", code, out)
	}
}

func TestBridgeMailboxAndTagMissingFlags(t *testing.T) {
	for _, tc := range []struct {
		resource, action string
		exit             int
		want             string
	}{
		{"mailbox", "resolve", 5, "mailbox name is required"},
		{"tag", "add", 2, "empty id"},
		{"tag", "remove", 2, "empty id"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			s := &workflowServer{}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), tc.resource, tc.action)
			code, out := runWorkflow(t, args, "")
			commands, _ := s.snapshot()
			if code != tc.exit || !strings.Contains(out, tc.want) || len(commands) == 0 || strings.Contains(strings.Join(commands, "\n"), "UID STORE") {
				t.Fatalf("exit=%d output=%s commands=%v", code, out, commands)
			}
		})
	}
}

func TestBridgeTagUpdateUsesFinalFlagValues(t *testing.T) {
	for _, tc := range []struct{ action, op string }{
		{"add", "+FLAGS.SILENT"},
		{"remove", "-FLAGS.SILENT"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			s := &workflowServer{}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "tag", tc.action, "--message-id", "7", "--message-id=imap:Archive:41", "--tag", "first", "--tag=reviewed")
			code, out := runWorkflow(t, args, "")
			commands, _ := s.snapshot()
			wire := strings.Join(commands, "\n")
			if code != 0 || !strings.Contains(wire, `SELECT "Archive"`) || strings.Count(wire, "UID STORE") != 1 || !strings.Contains(wire, "UID STORE 41 "+tc.op+" (reviewed)") {
				t.Fatalf("exit=%d output=%s commands=%v", code, out, commands)
			}
		})
	}
}
