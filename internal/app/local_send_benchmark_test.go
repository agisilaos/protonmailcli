package app

import (
	"fmt"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func BenchmarkLocalSend(b *testing.B) {
	cfg := config.Config{}
	cfg.Safety.RequireConfirmSendNonTTY = true
	const op = "local.message.send-item"
	for _, tc := range []struct {
		name string
		size int
		kind string
	}{
		{"full512KiB", 512, "full"},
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
			st := newReceiptBenchmarkState()
			st.Drafts = map[string]model.Draft{}
			items := make([]sendManyItem, 10)
			for i := range items {
				id := fmt.Sprint("draft", i)
				key := tc.name + id
				if tc.kind == "full" {
					key = "fresh" + id
				} else if tc.kind == "none" {
					key = ""
				}
				items[i] = sendManyItem{DraftID: id, ConfirmSend: id, IdempotencyKey: key}
				d := model.Draft{ID: id, To: []string{"test@example.invalid"}, Subject: fmt.Sprint("Subject ", i), Body: strings.Repeat("x", tc.size*1024)}
				if tc.kind == "hit" || tc.kind == "conflict" {
					old := map[string]any{"draftId": d.ID, "to": d.To, "subject": d.Subject, "body": d.Body}
					seedBenchmarkReceipt(b, st, key, op, old, batchItemResponse{OK: true, DraftID: id, SendPath: "local_state"})
					if tc.kind == "conflict" {
						d.Body += "!"
					}
				}
				st.Drafts[id] = d
			}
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
			path := writeBenchmarkJSON(b, b.TempDir(), "manifest", items)
			if tc.kind == "full" {
				benchmarkLocalPreview(b, st, []string{"message", "send-many", "--file", path}, `"success":10`)
				return
			}
			args := []string{"message", "send-many", "--file", path}
			for b.Loop() {
				r, changed, err := App{}.cmdMessage(messageTestRoute(b, true, args), globalOptions{dryRun: true, noInput: true}, cfg, st)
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
