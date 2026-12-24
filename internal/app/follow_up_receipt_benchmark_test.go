package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func BenchmarkFollowReceipt(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}, Messages: map[string]model.Message{"42": {ID: "42", From: "test@example.invalid", Subject: "Notice"}}}
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	for _, tc := range []struct {
		name string
		size int
		kind string
	}{
		{"bridge8", 8, "bridge"},
		{"bridge64", 64, "bridge"},
		{"bridgeReplay64", 64, "bridgeHit"},
		{"legacy64", 64, "bridgeLegacy"},
		{"bridgeConflict64", 64, "bridgeConflict"},
		{"local1", 1, "new"},
		{"local8", 8, "new"},
		{"local64", 64, "new"},
		{"local256", 256, "new"},
		{"local512", 512, "new"},
		{"file512", 512, "file"},
		{"replay64", 64, "hit"},
		{"conflict64", 64, "conflict"},
		{"full512", 512, "full"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			body := strings.Repeat("x", tc.size*1024)
			key := tc.name
			to := []string{"test@example.invalid"}
			refs := []string{"<parent@example.invalid>"}
			if strings.HasPrefix(tc.kind, "bridge") {
				mailbox := "INBOX"
				if tc.kind != "bridge" {
					if tc.kind == "bridgeLegacy" {
						mailbox = " INBOX "
					}
					old := map[string]any{"messageId": imapMessagePayloadID("INBOX", "42"), "body": body, "to": to, "subject": "Re: Notice", "inReplyTo": refs[0], "references": refs}
					if err := idempotencyStore(st, key, "message.follow-up", old, map[string]any{"source": "imap"}); err != nil {
						b.Fatal(err)
					}
					if tc.kind == "bridgeConflict" {
						refs = []string{refs[0], "<changed@example.invalid>"}
					}
				}
				wantHit := tc.kind == "bridgeHit" || tc.kind == "bridgeLegacy"

				b.ReportAllocs()
				for b.Loop() {
					buildPayload := func() map[string]any {
						return map[string]any{"messageId": imapMessagePayloadID(mailbox, "42"), "body": body, "to": to, "subject": "Re: Notice", "inReplyTo": refs[0], "references": refs}
					}
					if hit, _, err := followUpIdempotencyLookup(st, key, mailbox, "42", buildPayload); hit != wantHit || (err != nil) != (tc.kind == "bridgeConflict") {
						b.Fatal(hit, err)
					}
				}
				return
			}
			if tc.kind == "hit" || tc.kind == "conflict" {
				payload := map[string]any{"messageId": "42", "body": body, "to": to, "subject": "Re: Notice"}
				if e := idempotencyStore(st, key, "message.follow-up", payload, localMessageFollowUpResponse{Draft: model.Draft{ID: "saved", Body: body}, Source: "local"}); e != nil {
					b.Fatal(e)
				}
				if tc.kind == "conflict" {
					body += "!"
				}
			}
			args := []string{"--message-id", "42", "--idempotency-key", key}
			dir := b.TempDir()
			if tc.kind == "file" || tc.kind == "full" {
				if err := os.WriteFile(dir+"/body", []byte(body), 0600); err != nil {
					b.Fatal(err)
				}
				args = append(args, "--body-file", dir+"/body")
			} else {
				args = append(args, "--body", body)
			}
			b.ReportAllocs()
			if tc.kind == "full" {
				state, err := json.Marshal(st)
				if err != nil {
					b.Fatal(err)
				}
				if err = os.WriteFile(dir+"/state", state, 0600); err != nil {
					b.Fatal(err)
				}
				if err = os.WriteFile(dir+"/config", nil, 0600); err != nil {
					b.Fatal(err)
				}
				argv := append([]string{"--json", "--no-input", "--config", dir + "/config", "--state", dir + "/state", "--dry-run", "message", "follow-up"}, args...)
				for b.Loop() {
					var out strings.Builder
					if code := Run(argv, strings.NewReader(""), &out, io.Discard); code != 0 || !strings.Contains(out.String(), "wouldCreate") {
						b.Fatal(code, out.String())
					}
				}
				return
			}
			for b.Loop() {
				v, _, err := cmdMessage("follow-up", args, globalOptions{dryRun: true}, config.Config{}, st)
				if tc.kind == "conflict" {
					if errorCodeFromErr(err, "") != "idempotency_conflict" {
						b.Fatal(err)
					}
				} else if err != nil || v == nil {
					b.Fatal(v, err)
				} else if tc.kind == "hit" {
					if _, ok := v.(map[string]any); !ok {
						b.Fatal("no replay")
					}
				} else if !v.(messageFollowUpPlanResponse).WouldCreate {
					b.Fatal("invalid preview")
				}
			}
		})
	}
}
