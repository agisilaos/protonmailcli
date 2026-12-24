package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/model"
)

func TestBridgeSendReceiptCompatibility(t *testing.T) {
	for _, tc := range []struct {
		op    string
		force bool
	}{
		{"message.send", false}, {"message.send", true}, {"imap.message.send-item", false},
	} {
		t.Run(fmt.Sprintf("%s/force=%t", tc.op, tc.force), func(t *testing.T) {
			const id = " imap:Brouillons:42 "
			const source = "imap:Brouillons:42"
			d := bridge.DraftMessage{UID: "42", Mailbox: "Brouillons", To: []string{"a", "b"}, Subject: "subject", Body: "body\xff", InReplyTo: "<a>", References: "<b> <a>"}
			r := bridgeSendRequest{operation: tc.op, draftID: id, confirm: "42", force: tc.force, draft: &d}
			legacy := map[string]any{"draftId": id, "confirm": "42", "to": d.To, "subject": "subject", "body": d.Body, "headers": map[string]string{"In-Reply-To": "<a>", "References": "<b> <a>"}}
			if tc.op == "message.send" {
				legacy["force"] = tc.force
			}
			if !reflect.DeepEqual(r.payload(), legacy) {
				t.Fatalf("payload changed: %#v", r.payload())
			}
			st := &model.State{}
			if found, v, err := r.lookup(st, "key"); found || v != nil || err != nil || st.Idempotency != nil {
				t.Fatalf("fresh lookup: %v %v %v", found, v, err)
			}
			checkpoint := func(model.State) error { return nil }
			if err := reserveSend(st, "key", tc.op, legacy, source, checkpoint); err != nil {
				t.Fatal(err)
			}
			if found, v, err := r.lookup(st, "key"); !found || v != nil || errorCodeFromErr(err, "") != "imap_send_uncertain" {
				t.Fatalf("pending replay: %v %v %v", found, v, err)
			}
			response := map[string]any{"draftId": source, "sent": true}
			if err := completeSend(st, "key", tc.op, legacy, response, source, checkpoint); err != nil {
				t.Fatal(err)
			}
			saved := st.Idempotency["key"]
			if hit, v, err := r.lookup(st, "key"); !hit || err != nil || !reflect.DeepEqual(v, response) {
				t.Fatalf("completed replay: %v %v %v", hit, v, err)
			}
			changes := []func(*bridgeSendRequest){
				func(c *bridgeSendRequest) { c.confirm = "other" },
				func(c *bridgeSendRequest) { c.draftID = source },
				func(c *bridgeSendRequest) { c.draft.To = []string{"b", "a"} },
				func(c *bridgeSendRequest) { c.draft.Body = "body\xfe" },
				func(c *bridgeSendRequest) { c.draft.Subject += "!" },
				func(c *bridgeSendRequest) { c.draft.InReplyTo = "" },
				func(c *bridgeSendRequest) { c.draft.References += " <c>" },
			}
			if tc.op == "message.send" {
				changes = append(changes, func(c *bridgeSendRequest) { c.force = !c.force })
			}
			for i, change := range changes {
				changed, draft := r, d
				changed.draft = &draft
				change(&changed)
				if hit, v, err := changed.lookup(st, "key"); hit || v != nil || errorCodeFromErr(err, "") != "idempotency_conflict" {
					t.Fatalf("change %d: %v %v %v", i, hit, v, err)
				}
			}
			if !reflect.DeepEqual(st.Idempotency["key"], saved) {
				t.Fatal("lookup rewrote receipt")
			}
			if err := completeSend(st, "new", tc.op, r.payload(), response, source, checkpoint); err != nil {
				t.Fatal(err)
			}
			current := st.Idempotency["new"]
			current.CreatedAt = saved.CreatedAt
			if !reflect.DeepEqual(current, saved) {
				t.Fatalf("receipt changed: %#v vs %#v", current, saved)
			}
		})
	}
}

func BenchmarkBridgeReceipt(b *testing.B) {
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}}
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	for _, tc := range []struct {
		name string
		size int
		kind string
	}{
		{"fresh1KiB", 1, "new"},
		{"fresh8KiB", 8, "new"},
		{"fresh64KiB", 64, "new"},
		{"item64KiB", 64, "item"},
		{"replay64KiB", 64, "hit"},
		{"conflict64KiB", 64, "conflict"},
		{"record64KiB", 64, "store"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			d := bridge.DraftMessage{UID: "42", Mailbox: "Drafts", To: []string{"test@example.invalid"}, Subject: strings.Clone("Subject"), Body: strings.Repeat("x", tc.size*1024), InReplyTo: "<a@example.invalid>", References: "<b@example.invalid> <a@example.invalid>"}
			id := strings.Clone("imap-v2:Drafts:42")
			confirm := d.UID
			op := "message.send"
			if tc.kind == "item" {
				op = "imap.message.send-item"
			}
			key := tc.name
			resp := map[string]any{"sent": true, "draftId": id}
			if tc.kind == "hit" || tc.kind == "conflict" {
				old := map[string]any{"draftId": id, "confirm": confirm, "force": false, "to": d.To, "subject": d.Subject, "body": d.Body, "headers": draftThreadHeaders(d)}
				if e := idempotencyStore(st, key, op, old, resp); e != nil {
					b.Fatal(e)
				}
				if tc.kind == "conflict" {
					d.References += " <extra@example.invalid>"
				}
			}
			noop := func(model.State) error { return nil }
			b.ReportAllocs()
			for b.Loop() {
				request := bridgeSendRequest{draft: &d, draftID: id, confirm: confirm, operation: op}
				hit, cached, err := request.lookup(st, key)
				if hit != (tc.kind == "hit") || hit && cached == nil || (err != nil) != (tc.kind == "conflict") {
					b.Fatal(hit, err)
				}
				if tc.kind == "store" {
					payload := request.payload()
					if e := reserveSend(st, key, op, payload, id, noop); e != nil {
						b.Fatal(e)
					}
					if e := completeSend(st, key, op, payload, resp, id, noop); e != nil {
						b.Fatal(e)
					}
					delete(st.Idempotency, key)
				}
			}
		})
	}
}
