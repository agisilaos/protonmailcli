package app

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func TestPB11DraftBatchHonorsItemKeys(t *testing.T) {
	for _, behavior := range []string{"confirmed", "missing-uid"} {
		t.Run(behavior, func(t *testing.T) {
			port, count := draftIMAPServer(t, behavior)
			args := append(imapCommandArgs(t, port), "draft", "create-many", "--stdin")
			input := `[{"to":["synthetic@example.invalid"],"body":"one","idempotency_key":"item-key"},{"to":["synthetic@example.invalid"],"body":"one","idempotency_key":"item-key"}]`
			wantExit := 0
			if behavior != "confirmed" {
				wantExit = 4
			}
			for i := 0; i < 2; i++ {
				code, out := runWorkflow(t, args, input)
				if code != wantExit || count.Load() != 1 {
					t.Fatalf("run=%d exit=%d appends=%d out=%s", i, code, count.Load(), out)
				}
			}
		})
	}
}

func TestPB11SendBatchHonorsItemKeys(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	sent := captureWorkflowSMTP(t, args)
	args = append(args, "message", "send-many", "--stdin")
	input := `[{"draft_id":"41","confirm_send":"41","idempotency_key":"send-item-key"},{"draft_id":"41","confirm_send":"41","idempotency_key":"send-item-key"}]`
	for i := 0; i < 2; i++ {
		code, out := runWorkflow(t, args, input)
		if code != 0 || len(sent()) != 1 {
			t.Fatalf("run=%d exit=%d sends=%d out=%s", i, code, len(sent()), out)
		}
	}
}

func TestPB12SendBatchReplayPreservesFailureExit(t *testing.T) {
	for _, input := range []string{`[{"draft_id":"41","confirm_send":"41"},{"draft_id":"404","confirm_send":"404"}]`, `[{"draft_id":"404","confirm_send":"404"}]`} {
		t.Run(input, func(t *testing.T) {
			s := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, s))
			sent := captureWorkflowSMTP(t, args)
			args = append(args, "message", "send-many", "--stdin", "--idempotency-key", "batch-key")
			code, first := runWorkflow(t, args, input)
			next, second := runWorkflow(t, args, input)
			if code == 0 || next != code || len(sent()) > 1 {
				t.Fatalf("first=%d %s replay=%d %s sends=%d", code, first, next, second, len(sent()))
			}
		})
	}
}

func TestSendBatchStopsWhenAcceptedReceiptCannotBeSaved(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	sent := captureWorkflowSMTP(t, args)
	args = append(args, "message", "send-many", "--stdin")
	var out bytes.Buffer
	saves := 0
	a := App{Stdout: &out, Stderr: io.Discard, Stdin: strings.NewReader(`[{"draft_id":"41","confirm_send":"41","idempotency_key":"one"},{"draft_id":"41","confirm_send":"41","idempotency_key":"two"}]`), checkpoint: func(model.State) error {
		saves++
		if saves == 1 {
			return nil
		}
		return fmt.Errorf("synthetic disk unavailable")
	}}
	code := a.run(args)
	if code != 4 || len(sent()) != 1 || !strings.Contains(out.String(), `"code":"imap_send_uncertain"`) || !strings.Contains(out.String(), `"retryable":false`) {
		t.Fatalf("exit=%d sends=%d out=%s", code, len(sent()), out.String())
	}
}

func TestCompletedSendBatchReceiptPrecedesItemVerification(t *testing.T) {
	server := &workflowServer{}
	base := imapCommandArgs(t, newWorkflowServer(t, server))
	sent := captureWorkflowSMTP(t, base)
	itemArgs := append(base, "message", "send-many", "--stdin")
	commandArgs := append(append([]string(nil), itemArgs...), "--idempotency-key", "batch")
	const manifest = `[{"draft_id":"41","confirm_send":"41","idempotency_key":"item"}]`
	if code, out := runWorkflow(t, commandArgs, manifest); code != 0 {
		t.Fatalf("first batch: %d %s", code, out)
	}
	server.mu.Lock()
	server.raw += " changed"
	server.mu.Unlock()
	before, _ := server.snapshot()
	code, replay := runWorkflow(t, commandArgs, manifest)
	after, _ := server.snapshot()
	replayCommands := strings.Join(after[len(before):], "\n")
	if code != 0 || strings.Contains(replayCommands, "LOGIN ") || strings.Contains(replayCommands, "UID FETCH ") || len(sent()) != 1 {
		t.Fatalf("command receipt accessed the server: %d %s (%s)", code, replay, replayCommands)
	}
	if code, out := runWorkflow(t, itemArgs, manifest); code != 1 || !strings.Contains(out, "idempotency_conflict") || len(sent()) != 1 {
		t.Fatalf("item receipt did not verify the changed body: %d %s", code, out)
	}
}
