package app

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
)

func TestUncertainDraftDoesNotAdvertiseRetry(t *testing.T) {
	for _, behavior := range []string{"missing-uid", "lost-completion", "reject"} {
		t.Run(behavior, func(t *testing.T) {
			port, count := draftIMAPServer(t, behavior)
			args := append(imapCommandArgs(t, port), "draft", "create", "--to", "synthetic@example.invalid", "--body", "synthetic", "--idempotency-key", "audit-key")
			previous := smtpSendFn
			t.Cleanup(func() { smtpSendFn = previous })
			smtpCalls := 0
			smtpSendFn = func(bridge.SMTPConfig, bridge.SendInput) error {
				smtpCalls++
				return fmt.Errorf("synthetic fallback rejected")
			}
			var out bytes.Buffer
			exit := Run(args, strings.NewReader(""), &out, io.Discard)
			if behavior == "reject" {
				if exit != 4 || count.Load() != 0 || smtpCalls != 1 || !strings.Contains(out.String(), `"code":"imap_draft_create_failed"`) || !strings.Contains(out.String(), `"retryable":true`) {
					t.Fatalf("definite failure: exit=%d appends=%d smtp=%d output=%s", exit, count.Load(), smtpCalls, out.String())
				}
				return
			}
			if exit != 4 || count.Load() != 1 || smtpCalls != 0 {
				t.Fatalf("uncertain dispatch: exit=%d appends=%d smtp=%d output=%s", exit, count.Load(), smtpCalls, out.String())
			}
			for _, want := range []string{`"retryable":false`, `"code":"imap_draft_create_uncertain"`, `"category":"uncertain"`, `Inspect INBOX and Drafts before retrying`} {
				if !strings.Contains(out.String(), want) {
					t.Fatalf("missing %q: %s", want, out.String())
				}
			}
		})
	}
}

func TestDraftCreationErrorDistinguishesDefiniteFailures(t *testing.T) {
	definite := draftCreationError(fmt.Errorf("synthetic pre-write failure"))
	if classified := classifyCLIError(definite.code, definite.exit); !classified.Retryable || classified.Category != "transient" {
		t.Fatalf("definite failure: %+v", classified)
	}
}

func TestMessageLookupDistinguishesFetchFailureFromAbsence(t *testing.T) {
	for _, action := range []string{"get", "follow-up"} {
		for _, behavior := range []string{"fetch-failure", "empty-search"} {
			t.Run(action+"/"+behavior, func(t *testing.T) {
				port, writes := draftIMAPServer(t, behavior)
				args := imapCommandArgs(t, port)
				if action == "follow-up" {
					args = append(args, "--dry-run")
				}
				args = append(args, "message", action, "--message-id", "imap:INBOX:41")
				if action == "follow-up" {
					args = append(args, "--body", "synthetic")
				}
				var out, errout bytes.Buffer
				exit := Run(args, bytes.NewBuffer(nil), &out, &errout)
				wantExit, wantCode := 4, "imap_message_fetch_failed"
				if behavior == "empty-search" {
					wantExit, wantCode = 5, "not_found"
				}
				if exit != wantExit || !strings.Contains(out.String(), `"code":"`+wantCode+`"`) || strings.Contains(out.String(), `"ok":true`) || writes.Load() != 0 {
					t.Fatalf("exit=%d writes=%d out=%s err=%s", exit, writes.Load(), out.String(), errout.String())
				}
			})
		}
	}
}
