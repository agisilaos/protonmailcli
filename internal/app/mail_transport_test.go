package app

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func TestConcurrentDraftFallbackTransports(t *testing.T) {
	// Finish setting up the shared environment before either command starts.
	commands := make(map[string][]string)
	for _, uid := range []string{"91", "92"} {
		args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{appendFailure: true}))
		commands[uid] = append(args, "draft", "create", "--to", uid+"@example.invalid", "--body", "fixture", "--subject", uid)
	}
	entered := make(chan *bridge.TLSPolicy, len(commands))
	release := make(chan struct{})
	var wg sync.WaitGroup
	for uid, args := range commands {
		wg.Go(func() {
			var policy *bridge.TLSPolicy
			client := &fakeIMAPDraftClient{searchUIDs: map[string][]string{"INBOX": {"88"}, "Drafts": {uid}}}
			transport := mailTransport{
				send: func(cfg bridge.SMTPConfig, in bridge.SendInput) error {
					policy = cfg.TLSPolicy
					entered <- policy
					<-release
					if in.Subject != uid || len(in.To) != 1 || in.To[0] != uid+"@example.invalid" || len(in.EnvelopeTo) != 1 || in.EnvelopeTo[0] != cfg.Username {
						return fmt.Errorf("unexpected fallback envelope for %s", uid)
					}
					return nil
				},
				reconnect: func(_ config.Config, _ *model.State, got *bridge.TLSPolicy) (imapDraftClient, error) {
					if got == nil || got != policy {
						return nil, fmt.Errorf("fallback lost the original TLS policy")
					}
					return client, nil
				},
			}
			code, out := transport.runWorkflow(t, args, "")
			if code != 0 || !client.moved || !strings.Contains(out, "imap-v2:Drafts:"+uid) {
				t.Errorf("draft %s: exit=%d moved=%v output=%s", uid, code, client.moved, out)
			}
		})
	}
	defer wg.Wait()
	defer close(release)
	seen := make(map[*bridge.TLSPolicy]bool)
	for range commands {
		select {
		case policy := <-entered:
			if policy == nil || seen[policy] {
				t.Fatal("expected a distinct TLS policy for each invocation")
			}
			seen[policy] = true
		case <-time.After(5 * time.Second):
			t.Fatal("draft fallbacks did not overlap at SMTP")
		}
	}
}

func TestSingleSendUsesInvocationTransport(t *testing.T) {
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	calls := 0
	transport := mailTransport{send: func(cfg bridge.SMTPConfig, in bridge.SendInput) error {
		calls++
		if cfg.TLSPolicy == nil || len(in.To) != 1 || in.To[0] != "recipient@example.invalid" {
			t.Fatal("send lost its TLS policy or draft recipient")
		}
		return nil
	}}
	args = append(args, "message", "send", "--draft-id", "41", "--confirm-send", "41", "--idempotency-key", "isolated")
	for range 2 {
		code, out := transport.runWorkflow(t, args, "")
		if code != 0 || calls != 1 || !strings.Contains(out, `"sent":true`) {
			t.Fatalf("exit=%d calls=%d output=%s", code, calls, out)
		}
	}
}
