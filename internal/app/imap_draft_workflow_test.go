package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestPB22DraftListingUsesDiscoveredMailbox(t *testing.T) {
	for _, cmd := range [][]string{{"draft", "list"}, {"search", "drafts"}} {
		t.Run(strings.Join(cmd, "-"), func(t *testing.T) {
			s := &workflowServer{draftBox: "Brouillons"}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), cmd...)
			code, out := runWorkflow(t, args, "")
			cmds, _ := s.snapshot()
			if code != 0 || !strings.Contains(strings.Join(cmds, "\n"), `EXAMINE "Brouillons"`) {
				t.Fatalf("exit=%d out=%s commands=%v", code, out, cmds)
			}
		})
	}
}

func TestPB24DraftFetchFailureIsTransient(t *testing.T) {
	for _, cmd := range [][]string{{"draft", "get"}, {"draft", "update"}, {"message", "send"}} {
		t.Run(strings.Join(cmd, "-"), func(t *testing.T) {
			s := &workflowServer{fetchFailure: true}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), cmd...)
			args = append(args, "--draft-id", "41")
			code, out := runWorkflow(t, args, "")
			if code != 4 || strings.Contains(out, `"code":"not_found"`) || !strings.Contains(out, `"retryable":true`) {
				t.Fatalf("exit=%d out=%s", code, out)
			}
		})
	}
}

func TestPB05DraftUpdatePreservesOriginalUntilReplacementConfirmed(t *testing.T) {
	for _, failure := range []bool{true, false} {
		t.Run(fmt.Sprint(failure), func(t *testing.T) {
			s := &workflowServer{appendFailure: failure}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "draft", "update", "--draft-id", "41", "--subject", "changed")
			code, out := runWorkflow(t, args, "")
			cmds, _ := s.snapshot()
			appendAt, deleteAt := -1, -1
			for i, cmd := range cmds {
				if strings.Contains(cmd, " APPEND ") {
					appendAt = i
				}
				if strings.Contains(cmd, "UID STORE 41 ") {
					deleteAt = i
				}
			}
			if failure {
				if code == 0 || deleteAt >= 0 {
					t.Fatalf("failed replacement deleted original: exit=%d out=%s commands=%v", code, out, cmds)
				}
			} else if code != 0 || appendAt < 0 || deleteAt <= appendAt {
				t.Fatalf("replacement not preserved: exit=%d out=%s commands=%v", code, out, cmds)
			}
		})
	}
}

func TestPB27IMAPUpdateCanClearSubjectAndBody(t *testing.T) {
	s := &workflowServer{}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "draft", "update", "--draft-id", "41", "--subject", "", "--body", "")
	code, out := runWorkflow(t, args, "")
	_, raw := s.snapshot()
	if code != 0 || len(raw) != 1 || strings.Contains(raw[0], "Subject: original") || strings.Contains(raw[0], "original body") {
		t.Fatalf("exit=%d out=%s raw=%v", code, out, raw)
	}
}

func TestPB16IMAPRejectsInjectedHeadersBeforeWriting(t *testing.T) {
	for _, cmd := range [][]string{{"draft", "create", "--to", "recipient@example.invalid"}, {"draft", "update", "--draft-id", "41"}, {"message", "follow-up", "--message-id", "41"}} {
		t.Run(strings.Join(cmd[:2], "-"), func(t *testing.T) {
			s := &workflowServer{}
			args := append(imapCommandArgs(t, newWorkflowServer(t, s)), cmd...)
			args = append(args, "--subject", "subject\r\nBcc: injected@example.invalid\r\n\r\nchanged", "--body", "body")
			code, out := runWorkflow(t, args, "")
			cmds, raw := s.snapshot()
			if code != 2 || len(raw) != 0 || strings.Contains(strings.Join(cmds, "\n"), "UID STORE") {
				t.Fatalf("exit=%d out=%s raw=%v commands=%v", code, out, raw, cmds)
			}
		})
	}
}

func TestDraftUpdatePartialOutcomePreservesConfirmedID(t *testing.T) {
	s := &workflowServer{deleteFailure: true}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "draft", "update", "--draft-id", "41", "--subject", "changed")
	code, out := runWorkflow(t, args, "")
	_, raw := s.snapshot()
	if code != 4 || len(raw) != 1 || !strings.Contains(out, `"code":"imap_draft_update_uncertain"`) || !strings.Contains(out, `"retryable":false`) || !strings.Contains(out, "imap-v2:Drafts:91") || !strings.Contains(out, "imap-v2:Drafts:41") {
		t.Fatalf("exit=%d out=%s raw=%v", code, out, raw)
	}
}

func TestDraftCommandsRejectIDFromAnotherMailbox(t *testing.T) {
	for _, cmd := range [][]string{{"draft", "get"}, {"draft", "update"}, {"draft", "delete"}, {"message", "send"}, {"message", "send-many"}} {
		t.Run(strings.Join(cmd, "-"), func(t *testing.T) {
			s := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, s))
			sent := captureWorkflowSMTP(t, args)
			args = append(args, cmd...)
			input := ""
			if cmd[1] == "send-many" {
				args = append(args, "--stdin")
				input = `[{"draft_id":"imap:Archive:41","confirm_send":"imap:Archive:41"}]`
			} else {
				args = append(args, "--draft-id", "imap:Archive:41")
				if cmd[1] == "send" {
					args = append(args, "--confirm-send", "imap:Archive:41")
				}
			}
			code, out := runWorkflow(t, args, input)
			cmds, appended := s.snapshot()
			if code == 0 || !strings.Contains(out, "validation_error") || len(sent()) != 0 || len(appended) != 0 || strings.Contains(strings.Join(cmds, "\n"), "UID STORE") {
				t.Fatalf("exit=%d out=%s sends=%d appends=%d commands=%v", code, out, len(sent()), len(appended), cmds)
			}
		})
	}
}
