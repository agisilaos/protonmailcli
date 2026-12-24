package app

import (
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/model"
)

// Use in-memory checkpoints to measure receipt processing without disk latency.
func BenchmarkReceiptCheckpoint(b *testing.B) {
	const key = "receipt"
	const source = "imap:Brouillons:42"
	for _, op := range []string{"draft.create", "message.send"} {
		b.Run(op, func(b *testing.B) {
			draft := bridge.DraftMessage{UID: "42", Mailbox: "Brouillons", To: []string{"to@example.invalid"}, Subject: "Notice", Body: strings.Repeat("x", 8192)}
			var payload any = draftCreatePayload{To: draft.To, Subject: draft.Subject, Body: draft.Body}
			code := "imap_draft_create_uncertain"
			if op == "message.send" {
				payload = bridgeSendRequest{operation: op, draftID: source, confirm: "42", draft: &draft}.payload()
				code = "imap_send_uncertain"
			}
			reserve := func(st *model.State, checkpoint func(model.State) error) error {
				if op == "message.send" {
					return reserveSend(st, key, op, payload, source, checkpoint)
				}
				return reserveDraft(st, key, op, payload, draft.Mailbox, checkpoint)
			}
			b.Run("complete", func(b *testing.B) {
				st := newReceiptBenchmarkState()
				response := map[string]any{"ok": true}
				var status string
				checkpoint := func(state model.State) error { status = state.Idempotency[key].Status; return nil }
				b.ReportAllocs()
				for b.Loop() {
					if err := reserve(st, checkpoint); err != nil || status != "pending" {
						b.Fatalf("reserve: %s %v", status, err)
					}
					var err error
					if op == "message.send" {
						err = completeSend(st, key, op, payload, response, source, checkpoint)
					} else {
						err = completeDraft(st, key, op, payload, response, nil, "", checkpoint)
					}
					if err != nil || status != "complete" {
						b.Fatalf("complete: %s %v", status, err)
					}
				}
			})
			b.Run("pending", func(b *testing.B) {
				st := newReceiptBenchmarkState()
				if err := reserve(st, func(model.State) error { return nil }); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					err := pendingIdempotencyError(st, key, op)
					if failure, ok := err.(cliError); !ok || failure.code != code {
						b.Fatalf("pending: %v", err)
					}
				}
			})
		})
	}
}
