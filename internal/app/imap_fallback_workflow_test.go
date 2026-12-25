package app

import (
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func TestPB08FallbackPreservesIntendedRecipients(t *testing.T) {
	s := &workflowServer{appendFailure: true}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "draft", "create", "--to", "intended@example.invalid", "--body", "hello")
	oldSend, oldOpen := smtpSendFn, openBridgeClientFn
	t.Cleanup(func() { smtpSendFn = oldSend; openBridgeClientFn = oldOpen })
	var sent bridge.SendInput
	smtpSendFn = func(_ bridge.SMTPConfig, in bridge.SendInput) error { sent = in; return nil }
	openBridgeClientFn = func(config.Config, *model.State, *bridge.TLSPolicy) (imapDraftClient, string, string, error) {
		return &fakeIMAPDraftClient{draftMailbox: "Drafts", searchUIDs: map[string][]string{"INBOX": {"88"}, "Drafts": {"99"}}}, "", "", nil
	}
	code, out := runWorkflow(t, args, "")
	if code != 0 || len(sent.To) != 1 || sent.To[0] != "intended@example.invalid" || len(sent.EnvelopeTo) != 1 || sent.EnvelopeTo[0] != "synthetic@example.invalid" {
		t.Fatalf("exit=%d To=%v out=%s", code, sent.To, out)
	}
}

func TestPB09FallbackNeverReturnsSourceUID(t *testing.T) {
	s := &workflowServer{appendFailure: true}
	args := append(imapCommandArgs(t, newWorkflowServer(t, s)), "draft", "create", "--to", "intended@example.invalid", "--body", "hello", "--idempotency-key", "fallback-identity")
	oldSend, oldOpen := smtpSendFn, openBridgeClientFn
	t.Cleanup(func() { smtpSendFn = oldSend; openBridgeClientFn = oldOpen })
	sends := 0
	smtpSendFn = func(bridge.SMTPConfig, bridge.SendInput) error { sends++; return nil }
	openBridgeClientFn = func(config.Config, *model.State, *bridge.TLSPolicy) (imapDraftClient, string, string, error) {
		return &fakeIMAPDraftClient{draftMailbox: "Drafts", searchUIDs: map[string][]string{"INBOX": {"88"}, "Drafts": {}}}, "", "", nil
	}
	for i := 0; i < 2; i++ {
		code, out := runWorkflow(t, args, "")
		if code != 4 || !strings.Contains(out, `"code":"imap_draft_create_uncertain"`) || (strings.Contains(out, "imap:Drafts:88") || strings.Contains(out, "imap-v2:Drafts:88")) || sends != 1 {
			t.Fatalf("run=%d exit=%d sends=%d out=%s", i, code, sends, out)
		}
	}
}
