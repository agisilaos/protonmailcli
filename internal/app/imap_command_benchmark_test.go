package app

import (
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Measure dispatch, flag parsing and recovery before any Bridge connection.
func BenchmarkIMAPCommand(b *testing.B) {
	a := App{loadState: func(bool, string, ...string) error { return nil }}
	for _, tc := range []struct {
		action   string
		args     []string
		wantCode string
	}{
		{"get", []string{"--message-id", "0"}, "validation_error"},
		{"send", []string{"--draft-id", "42", "--idempotency-key", "saved"}, "imap_send_uncertain"},
		{"send-many", []string{"--idempotency-key", "saved"}, "imap_send_uncertain"},
		{"follow-up", []string{"--message-id", "42", "--idempotency-key", "saved"}, "imap_draft_create_uncertain"},
	} {
		b.Run(tc.action, func(b *testing.B) {
			args := append([]string{"message", tc.action}, tc.args...)
			st := newReceiptBenchmarkState()
			st.Idempotency["saved"] = model.IdempotencyRecord{Operation: "message." + tc.action, Status: "pending"}
			b.ReportAllocs()
			for b.Loop() {
				data, changed, err := a.cmdMessageIMAP(messageTestRoute(b, false, args), globalOptions{dryRun: true}, config.Config{}, st)
				if data != nil || changed || errorCodeFromErr(err, "") != tc.wantCode {
					b.Fatal(data, changed, err)
				}
			}
		})
	}
	b.Run("draftReplay", func(b *testing.B) {
		st := newReceiptBenchmarkState()
		args := []string{"draft", "create", "--to", "test@example.invalid", "--subject", "Notice", "--body", "hello", "--idempotency-key", "saved"}
		payload := draftCreatePayload{To: []string{"test@example.invalid"}, Subject: "Notice", Body: "hello"}
		seedBenchmarkReceipt(b, st, "saved", "draft.create", payload, map[string]string{"draftId": "42"})
		b.ReportAllocs()
		for b.Loop() {
			data, changed, err := a.cmdDraftIMAP(benchmarkDraftRoute(b, args, false), globalOptions{dryRun: true}, config.Config{}, st)
			if err != nil || changed || data.(map[string]any)["draftId"] != "42" {
				b.Fatal(data, changed, err)
			}
		}
	})
}
