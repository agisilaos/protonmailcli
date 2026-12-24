package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func TestBatchReceiptLookup(t *testing.T) {
	for _, tc := range []struct {
		op               string
		payload, changed any
		pending          cliError
	}{
		{"draft.create-many", []draftCreateBatchPayloadItem{{BodyFileFingerprint: "one"}, {}}, []draftCreateBatchPayloadItem{{BodyFileFingerprint: "two"}, {}}, pendingDraftError("")},
		{"message.send-many", []sendManyItem{{DraftID: "1"}, {DraftID: "2"}}, []sendManyItem{{DraftID: "2"}, {DraftID: "1"}}, pendingSendError("send has an unfinished recovery record")},
	} {
		t.Run(tc.op, func(t *testing.T) {
			st := &model.State{}
			check := func(op string, payload any, hit bool, want any, wantErr error) {
				t.Helper()
				found, result, err := idempotencyLookup(st, "batch", op, payload)
				if found != hit || !reflect.DeepEqual(result, want) || err != wantErr {
					t.Fatalf("%s got (%v, %#v, %#v), want (%v, %#v, %#v)", op, found, result, err, hit, want, wantErr)
				}
			}
			check(tc.op, tc.payload, false, nil, nil)
			if st.Idempotency != nil {
				t.Fatal("lookup created receipt state")
			}
			response := batchResultResponse{Source: "imap", Count: 2, Success: 1, Failed: 1, Results: []batchItemResponse{{OK: true}, {Index: 1, Error: "failed"}}}
			if err := idempotencyStore(st, "batch", tc.op, tc.payload, response); err != nil {
				t.Fatal(err)
			}
			response.exitCode = 10
			check(tc.op, tc.payload, true, response, nil)
			conflict := cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different payload"}
			check(tc.op, tc.changed, false, nil, conflict)
			check("other", tc.payload, false, nil, conflict)
			rec := st.Idempotency["batch"]
			rec.Status = "pending"
			st.Idempotency["batch"] = rec
			check(tc.op, tc.payload, true, nil, tc.pending)
			check(tc.op, tc.changed, false, nil, conflict)
			rec.Status = "complete"
			rec.Response = json.RawMessage("{")
			st.Idempotency["batch"] = rec
			found, result, err := idempotencyLookup(st, "batch", tc.op, tc.payload)
			var syntax *json.SyntaxError
			if found || result != nil || !errors.As(err, &syntax) {
				t.Fatalf("invalid receipt: %v %v %v", found, result, err)
			}
		})
	}
}

func TestMissingReceiptPreservesPayloadError(t *testing.T) {
	var unsupported *json.UnsupportedTypeError
	found, result, err := idempotencyLookup(&model.State{}, "new", "draft.create-many", make(chan int))
	if found || result != nil || !errors.As(err, &unsupported) {
		t.Fatalf("invalid payload: %v %v %v", found, result, err)
	}
}

func BenchmarkBatchReceipt(b *testing.B) {
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}}
	for i := range 100 {
		st.Idempotency[fmt.Sprint(i)] = model.IdempotencyRecord{}
	}
	items := make([]draftCreateItem, 100)
	sends := make([]sendManyItem, 100)
	for i := range items {
		items[i] = draftCreateItem{To: []string{"test@example.invalid"}, Subject: fmt.Sprint("Notice ", i), Body: strings.Repeat("a", 1024), bodyProvided: true}
		sends[i] = sendManyItem{DraftID: fmt.Sprint(i + 1), ConfirmSend: fmt.Sprint(i + 1)}
	}
	batch, err := prepareDraftBatch(items, st, "new")
	if err != nil {
		b.Fatal(err)
	}
	defer batch.close()
	const draft = "draft.create-many"
	response := batchResultResponse{Source: "imap"}
	if err := idempotencyStore(st, "saved", draft, batch.payload, response); err != nil {
		b.Fatal(err)
	}
	changed := append([]draftCreateBatchPayloadItem(nil), batch.payload...)
	changed[0].Subject = "changed"
	for _, tc := range []struct {
		name, key, op string
		payload       any
		hit, conflict bool
	}{
		{"draft1", "new", draft, batch.payload[:1], false, false},
		{"draft100", "new", draft, batch.payload, false, false},
		{"send100", "new", "message.send-many", sends, false, false},
		{"draft100Hit", "saved", draft, batch.payload, true, false},
		{"draft100Conflict", "saved", draft, changed, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				found, _, err := idempotencyLookup(st, tc.key, tc.op, tc.payload)
				if found != tc.hit || (err != nil) != tc.conflict {
					b.Fatal(found, err)
				}
			}
		})
	}
	b.Run("draft100PrepareLookup", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			prepared, err := prepareDraftBatch(items, st, "new")
			if err != nil {
				b.Fatal(err)
			}
			found, _, err := idempotencyLookup(st, "new", draft, prepared.payload)
			if closeErr := prepared.close(); closeErr != nil {
				b.Fatal(closeErr)
			}
			if found || err != nil {
				b.Fatal(found, err)
			}
		}
	})
	b.Run("draft100LookupStore", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if found, _, err := idempotencyLookup(st, "new", draft, batch.payload); found || err != nil {
				b.Fatal(found, err)
			}
			if err := idempotencyStore(st, "new", draft, batch.payload, response); err != nil {
				b.Fatal(err)
			}
			delete(st.Idempotency, "new")
		}
	})
}
