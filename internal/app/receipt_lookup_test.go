package app

import (
	"testing"

	"protonmailcli/internal/model"
)

func TestReceiptLookupMissDoesNotAllocate(t *testing.T) {
	// An empty key must bypass lookup even if present in the state file.
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{"": {}, "other": {}}}
	for name, key := range map[string]string{"empty": "", "fresh": "fresh"} {
		t.Run(name, func(t *testing.T) {
			build := func() map[string]any {
				t.Fatal("built a follow-up payload on a miss")
				return nil
			}
			check := func(hit bool, value any, err error) {
				if hit || value != nil || err != nil {
					t.Fatalf("unexpected lookup result: %v %v %v", hit, value, err)
				}
			}
			draft := draftCreatePayload{Body: "draft"}
			send := localSendPayload{Body: "send"}
			request := bridgeSendRequest{operation: "message.send"}
			var batch any = []sendManyItem{{DraftID: "42"}}
			allocs := testing.AllocsPerRun(100, func() {
				check(draft.lookup(st, key, "draft.create"))
				check(send.lookup(st, key))
				check(request.lookup(st, key))
				check(followUpIdempotencyLookup(st, key, "", "", build))
				check(followUpIdempotencyLookup(st, key, "INBOX", "42", build))
				check(idempotencyLookup(st, key, "message.send-many", batch))
			})
			if allocs != 0 {
				t.Fatalf("receipt misses allocated %v times per run", allocs)
			}
		})
	}
}

func TestFollowUpReplaysSavedConflictWithoutLegacyFallback(t *testing.T) {
	st := &model.State{}
	payload := map[string]any{"messageId": imapMessagePayloadID(" Project ", "42"), "body": "reply"}
	saved := cliError{exit: 6, code: "idempotency_conflict", msg: "saved failure", hint: "saved hint"}
	if err := completeDraft(st, "key", "message.follow-up", payload, nil, &saved, "", func(model.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	hit, v, err := followUpIdempotencyLookup(st, "key", " Project ", "42", func() map[string]any { return payload })
	if !hit || v != nil || err != saved {
		t.Fatalf("saved conflict: %v %v %#v", hit, v, err)
	}
}
