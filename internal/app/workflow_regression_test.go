package app

import (
	"strings"
	"testing"

	"protonmailcli/internal/store"
)

func TestIMAPMessageAndTagLockOnlyForReceipts(t *testing.T) {
	const plainBatch = `[{"draft_id":"41","confirm_send":"41"}]`
	const keyedItem = `[{"draft_id":"41","confirm_send":"41","idempotency_key":"row"}]`
	for _, tc := range []struct {
		name      string
		args      []string
		input     string
		wantBusy  bool
		wantSends int
	}{
		{"tag create", []string{"tag", "create", "--name", "work"}, "", false, 0},
		{"send", []string{"message", "send", "--draft-id", "41", "--confirm-send", "41"}, "", false, 1},
		{"send with key", []string{"message", "send", "--draft-id", "41", "--confirm-send", "41", "--idempotency-key", "one"}, "", true, 0},
		{"batch", []string{"message", "send-many", "--stdin"}, plainBatch, false, 1},
		{"batch with keyed item", []string{"message", "send-many", "--stdin"}, keyedItem, true, 0},
		{"batch with key", []string{"message", "send-many", "--stdin", "--idempotency-key", "batch"}, plainBatch, true, 0},
		{"follow-up", []string{"message", "follow-up", "--message-id", "41", "--body", "status"}, "", false, 0},
		{"follow-up with key", []string{"message", "follow-up", "--message-id", "41", "--body", "status", "--idempotency-key", "follow"}, "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &workflowServer{}
			base := imapCommandArgs(t, newWorkflowServer(t, s))
			sent := captureWorkflowSMTP(t, base)
			writer, err := store.New(base[4]).LockWriter()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			code, out := runWorkflow(t, append(base, tc.args...), tc.input)
			if tc.wantBusy {
				if code != 6 || !strings.Contains(out, "state_busy") {
					t.Fatalf("exit=%d out=%s", code, out)
				}
				commands, _ := s.snapshot()
				if len(commands) != 0 {
					t.Fatalf("contacted IMAP before acquiring lock: %v", commands)
				}
			} else if code != 0 {
				t.Fatalf("exit=%d out=%s", code, out)
			}
			if n := len(sent()); n != tc.wantSends {
				t.Fatalf("SMTP accepted %d messages, want %d", n, tc.wantSends)
			}
		})
	}
}

func TestPB10ThreadHeadersSurviveSendAndUpdate(t *testing.T) {
	for _, action := range []string{"send", "send-many", "update"} {
		t.Run(action, func(t *testing.T) {
			s := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, s))
			sent := captureWorkflowSMTP(t, args)
			input := ""
			if action == "update" {
				args = append(args, "draft", "update", "--draft-id", "41", "--subject", "changed")
			} else if action == "send" {
				args = append(args, "message", "send", "--draft-id", "41", "--confirm-send", "41")
			} else {
				args = append(args, "message", "send-many", "--stdin")
				input = `[{"draft_id":"41","confirm_send":"41"}]`
			}
			code, out := runWorkflow(t, args, input)
			_, raw := s.snapshot()
			if action != "update" {
				raw = sent()
			}
			if code != 0 || len(raw) != 1 || !strings.Contains(raw[0], "In-Reply-To: <parent@example.invalid>") || !strings.Contains(raw[0], "References: <root@example.invalid> <parent@example.invalid>") {
				t.Fatalf("exit=%d out=%s raw=%v", code, out, raw)
			}
		})
	}
}

func TestThreadHeadersParticipateInSendIdempotency(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	sent := captureWorkflowSMTP(t, args)
	args = append(args, "message", "send", "--draft-id", "41", "--confirm-send", "41", "--idempotency-key", "thread-key")
	if code, out := runWorkflow(t, args, ""); code != 0 {
		t.Fatalf("first exit=%d out=%s", code, out)
	}
	s.mu.Lock()
	s.raw = strings.ReplaceAll(s.raw, "<parent@example.invalid>", "<new-parent@example.invalid>")
	s.mu.Unlock()
	code, out := runWorkflow(t, args, "")
	if code != 6 || !strings.Contains(out, "idempotency_conflict") || len(sent()) != 1 {
		t.Fatalf("replay exit=%d sends=%d out=%s", code, len(sent()), out)
	}
}
