package app

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Bridge cases stop at UID validation or pending receipt recovery.
func BenchmarkMessageRoute(b *testing.B) {
	for _, tc := range []struct{ name, mode, command, code string }{
		{"get", "1", "message get --message-id m", ""},
		{"send", "1", "message send --draft-id d --confirm-send d", ""},
		{"sendMany", "1", "message send-many --stdin", ""},
		{"followUp", "1", "message follow-up --message-id m --to a@example.invalid --to b@example.invalid --body hello", ""},
		{"invalidUID", "0", "message get --message-id 0", "validation_error"},
		{"pendingSend", "0", "message send --draft-id 42 --confirm-send 42 --idempotency-key saved", "imap_send_uncertain"},
		{"pendingBatch", "0", "message send-many --stdin --idempotency-key saved", "imap_send_uncertain"},
		{"pendingFollowUp", "0", "message follow-up --message-id 42 --stdin --idempotency-key saved", "imap_draft_create_uncertain"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.Setenv("PMAIL_USE_LOCAL_STATE", tc.mode)
			args := strings.Fields(tc.command)
			st := newReceiptBenchmarkState()
			st.Drafts = map[string]model.Draft{"d": {ID: "d"}}
			st.Messages = map[string]model.Message{"m": {ID: "m", Subject: "Notice"}}
			if tc.mode == "0" {
				st.Idempotency["saved"] = model.IdempotencyRecord{Operation: "message." + args[1], Status: "pending"}
			}
			input := new(strings.Reader)
			a := App{Stdin: input, loadState: func(bool, string, ...string) error { return nil }}
			cfg := config.Default()
			g := globalOptions{dryRun: true, noInput: true}
			b.ReportAllocs()
			for b.Loop() {
				input.Reset(`[{"draft_id":"d","confirm_send":"d"}]`)
				leaf := newLeafCommand(args)
				if _, handled, err := leaf.offlineHelp(g, io.Discard); handled || err != nil {
					b.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					b.Fatal(err)
				}
				data, _, err := a.dispatch(leaf.route(), g, cfg, st)
				if tc.code == "" {
					if err != nil || data == nil {
						b.Fatal(data, err)
					}
				} else if errorCodeFromErr(err, "") != tc.code {
					b.Fatal(data, err)
				}
				if tc.name == "sendMany" && data.(batchResultResponse).Success != 1 {
					b.Fatal(data)
				}
			}
		})
	}
}

func BenchmarkMessagePreviewCLI(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	dir := b.TempDir()
	if err := os.WriteFile(dir+"/config.toml", nil, 0600); err != nil {
		b.Fatal(err)
	}
	state, err := json.Marshal(model.State{Drafts: map[string]model.Draft{"d": {ID: "d"}}})
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(dir+"/state.json", state, 0600); err != nil {
		b.Fatal(err)
	}
	args := []string{"--json", "--no-input", "--dry-run", "--config", dir + "/config.toml", "--state", dir + "/state.json", "message", "send", "--draft-id", "d", "--confirm-send", "d"}
	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 0 {
			b.Fatal(code)
		}
	}
}
