package app

import (
	"maps"
	"reflect"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func TestFollowUpLookupDefersPayloadUntilReceiptExists(t *testing.T) {
	st := &model.State{}
	for _, key := range []string{"", "new"} {
		hit, v, err := followUpIdempotencyLookup(st, key, "INBOX", "42", func() map[string]any {
			t.Fatal("built a payload without a receipt")
			return nil
		})
		if hit || v != nil || err != nil || st.Idempotency != nil {
			t.Fatalf("key %q: %v %v %v", key, hit, v, err)
		}
	}
}

func TestFollowUpReceiptVerifiesCompleteThread(t *testing.T) {
	const mailbox = " Project "
	const uid = "42"
	for _, legacy := range []bool{false, true} {
		st := &model.State{}
		payload := map[string]any{"messageId": "imap: Project :42", "to": []string{"a", "b"}, "subject": "Re: Notice", "body": "reply\xff", "inReplyTo": "<parent>", "references": []string{"<root>", "<parent>"}}
		saved := maps.Clone(payload)
		source := "imap: Project :42"
		if legacy {
			saved["messageId"] = "imap:Project:42"
			source = ""
		}
		response := map[string]any{"source": "imap", "draftId": "91"}
		checkpoint := func(model.State) error { return nil }
		if err := completeDraft(st, "key", "message.follow-up", saved, response, nil, source, checkpoint); err != nil {
			t.Fatal(err)
		}
		original := st.Idempotency["key"]
		lookup := func(p map[string]any) (bool, any, error) {
			calls := 0
			hit, v, err := followUpIdempotencyLookup(st, "key", mailbox, uid, func() map[string]any { calls++; return p })
			if calls != 1 {
				t.Fatalf("payload built %d times", calls)
			}
			return hit, v, err
		}
		if hit, v, err := lookup(payload); !hit || err != nil || !reflect.DeepEqual(v, response) {
			t.Fatalf("legacy=%v replay: %v %v %v", legacy, hit, v, err)
		}
		if payload["messageId"] != "imap: Project :42" {
			t.Fatal("lookup rewrote request identity")
		}
		for field, value := range map[string]any{"to": []string{"b", "a"}, "subject": "changed", "body": "reply\xfe", "inReplyTo": "<other>", "references": []string{"<parent>", "<root>"}} {
			changed := maps.Clone(payload)
			changed[field] = value
			if hit, v, err := lookup(changed); hit || v != nil || errorCodeFromErr(err, "") != "idempotency_conflict" {
				t.Fatalf("legacy=%v changed %s: %v %v %v", legacy, field, hit, v, err)
			}
		}
		if !reflect.DeepEqual(original, st.Idempotency["key"]) {
			t.Fatal("lookup changed saved receipt")
		}
	}
}

func TestLocalFollowUpReceiptPreviewAndReplay(t *testing.T) {
	st := &model.State{Messages: map[string]model.Message{"42": {ID: "42", Subject: "Notice", From: "test@example.invalid"}}, Drafts: map[string]model.Draft{}}
	run := func(body string, dry bool) (any, error) {
		args := []string{"message", "follow-up", "--message-id", "42", "--body", body, "--idempotency-key", "key"}
		v, _, err := App{}.cmdMessage(messageTestRoute(t, true, args), globalOptions{dryRun: dry}, config.Config{}, st)
		return v, err
	}
	if _, err := run("reply", true); err != nil || len(st.Drafts) != 0 || len(st.Idempotency) != 0 {
		t.Fatalf("fresh preview: %v", err)
	}
	if _, err := run("reply", false); err != nil {
		t.Fatal(err)
	}
	old := map[string]any{"messageId": "42", "subject": "Re: Notice", "to": []string{"test@example.invalid"}, "body": "reply"}
	hit, want, err := idempotencyLookup(st, "key", "message.follow-up", old)
	if !hit || err != nil {
		t.Fatalf("old receipt format: %v %v", hit, err)
	}
	for _, dry := range []bool{false, true} {
		if got, err := run("reply", dry); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("replay: %v %v", got, err)
		}
		if _, err := run("changed", dry); errorCodeFromErr(err, "") != "idempotency_conflict" {
			t.Fatalf("changed body: %v", err)
		}
	}
	if len(st.Drafts) != 1 {
		t.Fatalf("created %d drafts", len(st.Drafts))
	}
}
