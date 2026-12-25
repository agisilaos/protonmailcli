package app

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func TestLocalSendManyDuplicateKeysAndConfirmation(t *testing.T) {
	cfg := config.Config{}
	cfg.Safety.RequireConfirmSendNonTTY = true
	st := &model.State{Drafts: map[string]model.Draft{"a": {ID: "a", Body: "body"}, "b": {ID: "b", Body: "body"}}, Messages: map[string]model.Message{}}
	rows := []sendManyItem{
		{DraftID: "a", ConfirmSend: "a", IdempotencyKey: "key"},
		{DraftID: "a", ConfirmSend: "a", IdempotencyKey: "key"},
		{DraftID: "b", ConfirmSend: "b", IdempotencyKey: "key"},
		{DraftID: "a", ConfirmSend: "wrong", IdempotencyKey: "key"},
		{DraftID: "a", IdempotencyKey: "key"},
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/manifest"
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(dry, change bool) batchResultResponse {
		t.Helper()
		v, changed, err := App{}.cmdMessage(messageTestRoute(t, true, []string{"message", "send-many", "--file", path}), globalOptions{dryRun: dry, noInput: true}, cfg, st)
		if err != nil || changed != change {
			t.Fatalf("dry=%v changed=%v err=%v", dry, changed, err)
		}
		result := v.(batchResultResponse)
		if result.ExitCode() != 10 || len(result.Results) != 5 || result.Results[3].ErrorCode != "confirmation_required" || result.Results[4].ErrorCode != "validation_error" {
			t.Fatalf("unexpected results: %+v", result)
		}
		return result
	}
	preview := run(true, false)
	if preview.Success != 3 || len(st.Idempotency) != 0 || len(st.Messages) != 0 {
		t.Fatalf("preview reserved a key: %+v", preview)
	}
	first := run(false, true)
	if first.Success != 2 || first.Results[2].ErrorCode != "idempotency_conflict" || len(st.Messages) != 1 || len(st.Idempotency) != 1 {
		t.Fatalf("duplicate handling: %+v", first)
	}
	replay := first.Results[0]
	replay.Index = 1
	if !reflect.DeepEqual(replay, first.Results[1]) {
		t.Fatalf("duplicate did not reuse original result: %+v", first)
	}
	for _, dry := range []bool{false, true} {
		if got := run(dry, false); !reflect.DeepEqual(got, first) || len(st.Messages) != 1 {
			t.Fatalf("retry changed result: %+v", got)
		}
	}
}

func TestLocalSendReceiptCompatibility(t *testing.T) {
	for _, body := range []string{"", "hello <&> 世界", "\xff"} {
		p := localSendPayload{DraftID: "d", To: []string{"a", "b"}, Subject: "subject", Body: body}
		old := map[string]any{"draftId": p.DraftID, "to": p.To, "subject": p.Subject, "body": body}
		st := &model.State{}
		const op = "local.message.send-item"
		response := map[string]any{"ok": true, "draftId": "d"}
		if err := idempotencyStore(st, "legacy", op, old, response); err != nil {
			t.Fatal(err)
		}
		if hit, v, err := p.lookup(st, "legacy"); !hit || err != nil || !reflect.DeepEqual(v, response) {
			t.Fatalf("legacy replay: %v %v %v", hit, v, err)
		}
		if err := idempotencyStore(st, "current", op, p, response); err != nil {
			t.Fatal(err)
		}
		if hit, v, err := idempotencyLookup(st, "current", op, old); !hit || err != nil || !reflect.DeepEqual(v, response) {
			t.Fatalf("reverse replay: %v %v %v", hit, v, err)
		}
		conflict := cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different payload"}
		for _, change := range []func(*localSendPayload){
			func(c *localSendPayload) { c.To = []string{"b", "a"} },
			func(c *localSendPayload) { c.Subject += "!" },
			func(c *localSendPayload) { c.Body = "\xfe" },
			func(c *localSendPayload) { c.DraftID = "other" },
		} {
			changed := p
			change(&changed)
			if hit, v, err := changed.lookup(st, "legacy"); hit || v != nil || err != conflict {
				t.Fatalf("changed draft: %v %v %#v", hit, v, err)
			}
		}
		rec := st.Idempotency["legacy"]
		rec.Operation = "local.draft.create-item"
		st.Idempotency["legacy"] = rec
		if hit, v, err := p.lookup(st, "legacy"); hit || v != nil || err != conflict {
			t.Fatalf("wrong operation: %v %v %#v", hit, v, err)
		}
	}
}

func FuzzLocalSendReceiptCompatibility(f *testing.F) {
	f.Add("d", "recipient@example.invalid", "subject", "body")
	f.Add("", "", "", "\xff")
	f.Add("draft", "\xfe", "<>&", "\u2028")
	f.Fuzz(func(t *testing.T, id, to, subject, body string) {
		p := localSendPayload{DraftID: id, To: []string{to}, Subject: subject, Body: body}
		want, err := payloadHash(map[string]any{"draftId": id, "to": p.To, "subject": subject, "body": body})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := payloadHash(p); err != nil || got != want {
			t.Fatalf("receipt hash %q, want %q (err=%v)", got, want, err)
		}
	})
}
