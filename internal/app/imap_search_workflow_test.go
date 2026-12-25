package app

import (
	"strings"
	"testing"
)

func TestPB03TagDryRunDoesNotStore(t *testing.T) {
	for _, action := range []string{"add", "remove"} {
		t.Run(action, func(t *testing.T) {
			s := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, s))
			args = append(args, "--dry-run", "tag", action, "--message-id", "41", "--tag", "reviewed")
			code, out := runWorkflow(t, args, "")
			cmds, _ := s.snapshot()
			if code != 0 || strings.Contains(strings.Join(cmds, "\n"), "UID STORE") || strings.Contains(out, `"changed":true`) {
				t.Fatalf("exit=%d out=%s commands=%v", code, out, cmds)
			}
		})
	}
}

func TestPB07TagPreservesMailbox(t *testing.T) {
	s := &workflowServer{}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "tag", "add", "--message-id", "imap:Archive:41", "--tag", "reviewed")
	code, out := runWorkflow(t, args, "")
	cmds, _ := s.snapshot()
	if code != 0 || !strings.Contains(strings.Join(cmds, "\n"), `SELECT "Archive"`) || !strings.Contains(out, `"messageId":"imap:Archive:41"`) {
		t.Fatalf("exit=%d out=%s commands=%v", code, out, cmds)
	}
}

func TestPB20ColonMailboxIDRoundTrip(t *testing.T) {
	s := &workflowServer{}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "message", "get", "--message-id", "imap:Project:2026:41")
	code, out := runWorkflow(t, args, "")
	cmds, _ := s.snapshot()
	if code != 0 || !strings.Contains(strings.Join(cmds, "\n"), `EXAMINE "Project:2026"`) || !strings.Contains(out, `"id":"imap:Project:2026:41"`) {
		t.Fatalf("exit=%d out=%s commands=%v", code, out, cmds)
	}
}

func TestPB21CollidingMailboxIDsAreAmbiguous(t *testing.T) {
	s := &workflowServer{boxes: []string{"Work-A", "Work_A"}}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "mailbox", "resolve", "--name", "work_a")
	code, out := runWorkflow(t, args, "")
	if code == 0 || !strings.Contains(out, "ambiguous") {
		t.Fatalf("exit=%d out=%s", code, out)
	}
}

func TestPB04SearchEscapesLiteralBackslashesAndRejectsControls(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	code, out := runWorkflow(t, append(append([]string(nil), args...), "search", "messages", "--subject", `C:\work "review"`), "")
	cmds, _ := s.snapshot()
	if code != 0 || !strings.Contains(strings.Join(cmds, "\n"), `SUBJECT "C:\\work \"review\""`) {
		t.Fatalf("literal exit=%d out=%s commands=%v", code, out, cmds)
	}
	code, out = runWorkflow(t, append(append([]string(nil), args...), "search", "messages", "--subject", "line\r\nnext"), "")
	if code != 2 {
		t.Fatalf("control exit=%d out=%s", code, out)
	}
}

func TestPB04TagSearchUsesIMAPKeywordAtom(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	code, out := runWorkflow(t, append(append([]string(nil), args...), "search", "messages", "--has-tag", "reviewed"), "")
	cmds, _ := s.snapshot()
	if code != 0 || !strings.Contains(strings.Join(cmds, "\n"), "UID SEARCH KEYWORD reviewed") {
		t.Fatalf("exit=%d out=%s commands=%v", code, out, cmds)
	}
	code, out = runWorkflow(t, append(append([]string(nil), args...), "search", "messages", "--has-tag", "bad tag"), "")
	if code != 2 {
		t.Fatalf("invalid keyword exit=%d out=%s", code, out)
	}
}

func TestMessageSearchRecognizesLowercaseIMAPResults(t *testing.T) {
	server := &workflowServer{lowercaseSearch: true}
	args := append(imapCommandArgs(t, newWorkflowServer(t, server)), "search", "messages")
	code, out := runWorkflow(t, args, "")
	if code != 0 || !strings.Contains(out, `"id":"imap:INBOX:41"`) {
		t.Fatalf("exit=%d out=%s", code, out)
	}
}

func TestPB23SinceIDLowerBound(t *testing.T) {
	for _, kind := range []string{"messages", "drafts"} {
		t.Run(kind, func(t *testing.T) {
			s := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, s))
			for _, tc := range []struct{ bound, count string }{{"42", "0"}, {"41", "1"}} {
				code, out := runWorkflow(t, append(append([]string(nil), args...), "search", kind, "--since-id", tc.bound), "")
				if code != 0 || !strings.Contains(out, `"count":`+tc.count) {
					t.Fatalf("bound=%s exit=%d out=%s", tc.bound, code, out)
				}
			}
		})
	}
}
