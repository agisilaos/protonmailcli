package app

import (
	"errors"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func BenchmarkIMAPDraftBatch(b *testing.B) {
	st := newReceiptBenchmarkState()
	items := make([]draftCreateItem, 10)
	results := make([]batchItemResponse, len(items))
	for i := range items {
		items[i] = draftCreateItem{To: []string{"to@example.invalid"}, Subject: "Notice", Body: "Hello", bodyProvided: true}
		results[i] = batchItemResponse{Index: i, OK: true}
	}
	path := writeBenchmarkJSON(b, b.TempDir(), "manifest.json", items)
	batch, err := prepareDraftBatch(nil, items, st, "batch")
	if err != nil {
		b.Fatal(err)
	}
	seedBenchmarkReceipt(b, st, "batch", "draft.create-many", batch.payload, draftCreationBatchResult(results, len(items)))
	if err := batch.close(); err != nil {
		b.Fatal(err)
	}
	a := App{loadState: func(bool, string, ...string) error { return nil }}
	args := []string{"--file", path, "--idempotency-key", "batch"}
	b.ReportAllocs()
	for b.Loop() {
		data, changed, err := a.cmdDraftIMAP("create-many", args, globalOptions{dryRun: true}, config.Config{}, st)
		result, ok := data.(batchResultResponse)
		if err != nil || changed || !ok || result.Success != len(items) {
			b.Fatalf("replay returned %+v, changed=%v, err=%v", data, changed, err)
		}
	}
}

func BenchmarkIMAPDraftFallback(b *testing.B) {
	for _, tc := range []struct {
		name      string
		appendErr error
		uid, path string
		wantErr   error
		sends     int
	}{
		{"accepted", nil, "1", "imap_append", nil, 0},
		{"rejected", bridge.ErrAppendRejected, "99", "smtp_move_fallback", nil, 1},
		{"uncertain", bridge.ErrAppendUncertain, "", "", bridge.ErrAppendUncertain, 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.Setenv("PMAIL_SMTP_PASSWORD", "synthetic")
			send, open := smtpSendFn, openBridgeClientFn
			b.Cleanup(func() { smtpSendFn, openBridgeClientFn = send, open })
			primary := &fakeIMAPDraftClient{appendErr: tc.appendErr}
			secondary := &fakeIMAPDraftClient{searchUIDs: map[string][]string{"INBOX": {"88"}, "Drafts": {"99"}}}
			sends := 0
			smtpSendFn = func(bridge.SMTPConfig, bridge.SendInput) error { sends++; return nil }
			openBridgeClientFn = func(config.Config, *model.State, *bridge.TLSPolicy) (imapDraftClient, string, string, error) {
				return secondary, "", "", nil
			}
			cfg := config.Default()
			cfg.Bridge.Username = "user@example.invalid"
			st := &model.State{}
			to := []string{"to@example.invalid"}
			b.ReportAllocs()
			for b.Loop() {
				sends, secondary.moved = 0, false
				draft, path, err := saveDraftWithFallback(primary, cfg, st, cfg.Bridge.Username, to, "s", "b", "raw", nil, nil)
				if draft.UID != tc.uid || path != tc.path || !errors.Is(err, tc.wantErr) || secondary.moved != (tc.appendErr == bridge.ErrAppendRejected) || sends != tc.sends {
					b.Fatalf("uid=%q path=%q sends=%d moved=%v err=%v", draft.UID, path, sends, secondary.moved, err)
				}
			}
		})
	}
}
