package app

import (
	"io"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Bridge cases finish before credentials or network access.
func BenchmarkDraftRoute(b *testing.B) {
	for _, tc := range []struct{ name, mode, command, code string }{
		{"create", "1", "draft create --to a@example.invalid --to b@example.invalid --subject Notice --body hello --tag tax", ""},
		{"get", "1", "draft get --draft-id d", ""},
		{"update", "1", "draft update --draft-id d --subject= --body=hello", ""},
		{"delete", "1", "draft delete --draft-id d", ""},
		{"list", "0", "draft list --query hello --limit 3 --cursor 1", "config_error"},
		{"replay", "0", "draft create --to a@example.invalid --subject Notice --body hello --idempotency-key saved", ""},
		{"pendingBatch", "0", "draft create-many --stdin --idempotency-key pending", "imap_draft_create_uncertain"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.Setenv("PMAIL_USE_LOCAL_STATE", tc.mode)
			st := newReceiptBenchmarkState()
			st.Drafts = map[string]model.Draft{"d": {ID: "d"}}
			st.Idempotency["pending"] = model.IdempotencyRecord{Operation: "draft.create-many", Status: "pending"}
			seedBenchmarkReceipt(b, st, "saved", "draft.create", draftCreatePayload{To: []string{"a@example.invalid"}, Subject: "Notice", Body: "hello"}, map[string]string{"draftId": "42"})
			a := App{Stdin: strings.NewReader(""), loadState: func(bool, string, ...string) error { return nil }}
			args := strings.Fields(tc.command)
			g := globalOptions{dryRun: true}
			b.ReportAllocs()
			for b.Loop() {
				leaf := newLeafCommand(args)
				if _, handled, err := leaf.offlineHelp(g, io.Discard); handled || err != nil {
					b.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					b.Fatal(err)
				}
				data, _, err := a.dispatch(leaf.route(), g, config.Config{}, st)
				if tc.code == "" {
					if err != nil || data == nil {
						b.Fatal(data, err)
					}
				} else if errorCodeFromErr(err, "") != tc.code {
					b.Fatal(data, err)
				}
			}
		})
	}
}

func BenchmarkDraftPreviewCLI(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	dir := b.TempDir()
	if err := os.WriteFile(dir+"/config.toml", nil, 0600); err != nil {
		b.Fatal(err)
	}
	args := []string{"--json", "--dry-run", "--config", dir + "/config.toml", "--state", dir + "/state.json", "draft", "create", "--to", "a@example.invalid", "--subject", "Notice", "--stdin"}
	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, strings.NewReader("hello"), io.Discard, io.Discard); code != 0 {
			b.Fatal(code)
		}
	}
}

// Call inside b.Loop so each iteration includes one fresh parse.
func benchmarkDraftRoute(b *testing.B, args []string, local bool) commandRoute {
	leaf := leafCommand{args: args, local: local}
	if err := leaf.validateArguments(); err != nil {
		b.Fatal(err)
	}
	return leaf.route()
}
