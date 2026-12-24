package app

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func TestDraftReceiptCompatibility(t *testing.T) {
	for _, op := range []string{"draft.create", "imap.draft.create-item", "local.draft.create-item"} {
		t.Run(op, func(t *testing.T) {
			for _, body := range []string{"", "test <&>\nΑρχείο", "\xff"} {
				to := []string{"one@example.invalid", "two@example.invalid"}
				legacy := map[string]any{"to": to, "subject": "title", "body": body}
				d := draftCreatePayload{To: to, Subject: "title", Body: body}
				st := &model.State{}
				check := func(p draftCreatePayload, operation string, hit bool, want any, wantErr error) {
					t.Helper()
					gotHit, got, err := p.lookup(st, "key", operation)
					if gotHit != hit || !reflect.DeepEqual(got, want) || err != wantErr {
						t.Fatalf("body=%q got (%t, %#v, %#v), want (%t, %#v, %#v)", body, gotHit, got, err, hit, want, wantErr)
					}
				}
				check(d, op, false, nil, nil)
				if st.Idempotency != nil {
					t.Fatal("lookup reserved a missing key")
				}
				response := map[string]any{"draftId": "42", "ok": true}
				if err := idempotencyStore(st, "key", op, legacy, response); err != nil {
					t.Fatal(err)
				}
				saved := st.Idempotency["key"]
				check(d, op, true, response, nil)
				conflict := cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different payload"}
				check(d, "other", false, nil, conflict)
				changed := d
				changed.To = []string{to[1], to[0]}
				check(changed, op, false, nil, conflict)
				changed = d
				changed.Subject += "!"
				check(changed, op, false, nil, conflict)
				changed = d
				changed.Body = "\xfe"
				check(changed, op, false, nil, conflict)
				if !reflect.DeepEqual(st.Idempotency["key"], saved) {
					t.Fatal("lookup modified the receipt")
				}

				rec := saved
				rec.Status = "pending"
				rec.DraftDestination = "Archive/Drafts"
				st.Idempotency["key"] = rec
				check(d, op, true, nil, pendingDraftError(rec.DraftDestination))
				check(changed, op, false, nil, conflict)
				rec.Status = "complete"
				rec.Failure = &model.IdempotencyFailure{Exit: 4, Code: "imap_draft_create_failed", Message: "failed", Hint: "saved"}
				st.Idempotency["key"] = rec
				check(d, op, true, nil, cliError{exit: 4, code: "imap_draft_create_failed", msg: "failed", hint: "saved"})

				if err := idempotencyStore(st, "new", op, d, response); err != nil {
					t.Fatal(err)
				}
				current := st.Idempotency["new"]
				current.CreatedAt = saved.CreatedAt
				if !reflect.DeepEqual(current, saved) {
					t.Fatalf("receipt changed: %#v vs %#v", current, saved)
				}
				hit, cached, err := idempotencyLookup(st, "new", op, legacy)
				if !hit || err != nil || !reflect.DeepEqual(cached, response) {
					t.Fatalf("legacy replay: %v %v %v", hit, cached, err)
				}
			}
		})
	}
}

func FuzzDraftReceiptCompatibility(f *testing.F) {
	f.Add("one@example.invalid", "subject", "body")
	f.Add("", "", "\xff")
	f.Add("\xff", "\u2028", "<>&")
	f.Fuzz(func(t *testing.T, to, subject, body string) {
		p := draftCreatePayload{To: []string{to}, Subject: subject, Body: body}
		want, err := payloadHash(map[string]any{"to": p.To, "subject": subject, "body": body})
		if err != nil {
			t.Fatal(err)
		}
		got, err := payloadHash(p)
		if err != nil || got != want {
			t.Fatalf("hash=%s want %s, err=%v", got, want, err)
		}
	})
}

func BenchmarkDraftLookup(b *testing.B) {
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}}
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	to := []string{"test@example.invalid"}
	const op = "draft.create"
	subject := strings.Clone("Notice")
	body64 := strings.Repeat("x", 65536)
	response := map[string]string{"draftId": "42"}
	if e := idempotencyStore(st, "saved", op, map[string]any{"to": to, "subject": subject, "body": body64}, response); e != nil {
		b.Fatal(e)
	}
	invalid := body64[:len(body64)-1] + "\xff"
	if err := idempotencyStore(st, "invalid", op, map[string]any{"to": to, "subject": subject, "body": invalid}, response); err != nil {
		b.Fatal(err)
	}
	for _, size := range []int{1024, 65536} {
		body := body64[:size]
		if err := idempotencyStore(st, fmt.Sprint("full", size), op, map[string]any{"to": to, "subject": subject, "body": body}, draftResponse{Draft: draftRecord{ID: "42", Body: body, To: to, Subject: subject}, Source: "imap"}); err != nil {
			b.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, key, body      string
		hit, conflict, store bool
	}{
		{"new1KiB", "new", body64[:1024], false, false, false},
		{"new8KiB", "new", body64[:8192], false, false, false},
		{"new64KiB", "new", body64, false, false, false},
		{"replayFull1KiB", "full1024", body64[:1024], true, false, false},
		{"replayFull64KiB", "full65536", body64, true, false, false},
		{"replayInvalid64KiB", "invalid", invalid, true, false, false},
		{"replay64KiB", "saved", body64, true, false, false},
		{"conflict64KiB", "saved", body64 + "x", false, true, false},
		{"lookupStore64KiB", "new", body64, false, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				payload := draftCreatePayload{To: to, Subject: subject, Body: tc.body}
				hit, cached, err := payload.lookup(st, tc.key, op)
				if (hit && cached == nil) || hit != tc.hit || (err != nil) != tc.conflict {
					b.Fatal(hit, err)
				}
				if tc.store {
					if e := idempotencyStore(st, tc.key, op, payload, response); e != nil {
						b.Fatal(e)
					}
					delete(st.Idempotency, tc.key)
				}
			}
		})
	}
	b.Run("localPreview10x64KiB", func(b *testing.B) {
		dir := b.TempDir()
		body := dir + "/body"
		if err := os.WriteFile(body, []byte(body64), 0600); err != nil {
			b.Fatal(err)
		}
		items := make([]draftCreateItem, 10)
		for i := range items {
			items[i] = draftCreateItem{To: to, Subject: subject, BodyFile: body, IdempotencyKey: fmt.Sprint("fresh", i)}
		}
		data, e := json.Marshal(items)
		if e != nil {
			b.Fatal(e)
		}
		if e = os.WriteFile(dir+"/manifest", data, 0600); e != nil {
			b.Fatal(e)
		}
		args := []string{"--file", dir + "/manifest"}
		b.ReportAllocs()
		for b.Loop() {
			r, changed, err := cmdDraft("create-many", args, globalOptions{dryRun: true}, st)
			if err != nil || changed || r.(batchResultResponse).Success != 10 {
				b.Fatal(r, err)
			}
		}
	})
}
