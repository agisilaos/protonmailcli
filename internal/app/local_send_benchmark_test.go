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

func BenchmarkLocalSend(b *testing.B) {
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}, Drafts: map[string]model.Draft{}}
	cfg := config.Config{}
	cfg.Safety.RequireConfirmSendNonTTY = true
	const op = "local.message.send-item"
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	b.Run("full512KiB", benchmarkLocalSendFull)
	for _, tc := range []struct {
		name string
		size int
		kind string
	}{
		{"lookup8KiB", 8, "lookup"},
		{"preview1KiB", 1, "new"},
		{"preview8KiB", 8, "new"},
		{"preview64KiB", 64, "new"},
		{"preview512KiB", 512, "new"},
		{"preview1MiB", 1024, "new"},
		{"replay64KiB", 64, "hit"},
		{"conflict64KiB", 64, "conflict"},
		{"unkeyed64KiB", 64, "none"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			items := make([]sendManyItem, 10)
			for i := range items {
				id := fmt.Sprint("draft", i)
				key := tc.name + id
				if tc.kind == "none" {
					key = ""
				}
				items[i] = sendManyItem{DraftID: id, ConfirmSend: id, IdempotencyKey: key}
				d := model.Draft{ID: id, To: []string{"test@example.invalid"}, Subject: fmt.Sprint("Subject ", i), Body: strings.Repeat("x", tc.size*1024)}
				if tc.kind == "hit" || tc.kind == "conflict" {
					old := map[string]any{"draftId": d.ID, "to": d.To, "subject": d.Subject, "body": d.Body}
					if e := idempotencyStore(st, key, op, old, batchItemResponse{OK: true, DraftID: id, SendPath: "local_state"}); e != nil {
						b.Fatal(e)
					}
					if tc.kind == "conflict" {
						d.Body += "!"
					}
				}
				st.Drafts[id] = d
			}
			data, e := json.Marshal(items)
			if e != nil {
				b.Fatal(e)
			}
			path := b.TempDir() + "/manifest"
			if e = os.WriteFile(path, data, 0600); e != nil {
				b.Fatal(e)
			}
			args := []string{"--file", path}
			b.ReportAllocs()
			if tc.kind == "lookup" {
				d := st.Drafts[items[0].DraftID]
				it := items[0]
				for b.Loop() {
					payload := localSendPayload{DraftID: d.ID, To: d.To, Subject: d.Subject, Body: d.Body}
					if found, _, err := payload.lookup(st, it.IdempotencyKey); found || err != nil {
						b.Fatal(found, err)
					}
				}
				return
			}
			for b.Loop() {
				r, changed, err := cmdMessage("send-many", args, globalOptions{dryRun: true, noInput: true}, cfg, st)
				if err != nil || changed {
					b.Fatal(r, err)
				}
				result := r.(batchResultResponse)
				if result.Count != 10 || len(result.Results) != 10 {
					b.Fatal(result)
				}
				for i, row := range result.Results {
					if row.Index != i || row.DraftID != items[i].DraftID || row.OK != (tc.kind != "conflict") || row.DryRun != (tc.kind == "new" || tc.kind == "none") || (tc.kind == "conflict" && row.ErrorCode != "idempotency_conflict") {
						b.Fatal(row)
					}
				}
			}
		})
	}
}

func benchmarkLocalSendFull(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	dir := b.TempDir()
	st := model.State{Drafts: map[string]model.Draft{}, Idempotency: map[string]model.IdempotencyRecord{}}
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	items := make([]sendManyItem, 10)
	for i := range items {
		id := fmt.Sprint("draft", i)
		items[i] = sendManyItem{DraftID: id, ConfirmSend: id, IdempotencyKey: "fresh" + id}
		st.Drafts[id] = model.Draft{ID: id, To: []string{"test@example.invalid"}, Subject: fmt.Sprint("Subject ", i), Body: strings.Repeat("x", 512*1024)}
	}
	for name, v := range map[string]any{"manifest": items, "state": st} {
		data, e := json.Marshal(v)
		if e != nil {
			b.Fatal(e)
		}
		if e = os.WriteFile(dir+"/"+name, data, 0600); e != nil {
			b.Fatal(e)
		}
	}
	if e := os.WriteFile(dir+"/config", nil, 0600); e != nil {
		b.Fatal(e)
	}
	args := []string{"--json", "--no-input", "--config", dir + "/config", "--state", dir + "/state", "--dry-run", "message", "send-many", "--file", dir + "/manifest"}
	b.ReportAllocs()
	for b.Loop() {
		var out strings.Builder
		if code := Run(args, strings.NewReader(""), &out, io.Discard); code != 0 || !strings.Contains(out.String(), `"success":10`) {
			b.Fatal(code, out.String())
		}
	}
}
