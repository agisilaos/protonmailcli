package app

import (
	"encoding/json"

	"protonmailcli/internal/model"
)

func receiptOperationConflict(st *model.State, key, operation string) error {
	if record, exists := st.Idempotency[key]; key != "" && exists && record.Operation != operation {
		return cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different operation"}
	}
	return nil
}

// Keep the field order and JSON keys of the original sorted map. Existing
// receipts compare the hash of these exact bytes, including empty fields.
type draftCreatePayload struct {
	Body    string   `json:"body"`
	Subject string   `json:"subject"`
	To      []string `json:"to"`
}

func (d *draftCreatePayload) lookup(st *model.State, key, op string) (bool, any, error) {
	return lookupReceipt(st, key, op, d)
}

const localSendOperation = "local.message.send-item"

// Match the original map's sorted JSON keys, including empty values.
type localSendPayload struct {
	Body    string   `json:"body"`
	DraftID string   `json:"draftId"`
	Subject string   `json:"subject"`
	To      []string `json:"to"`
}

func (p *localSendPayload) lookup(st *model.State, key string) (bool, any, error) {
	return lookupReceipt(st, key, localSendOperation, p)
}

// These requests cannot fail to encode on a miss. Keep them typed until
// a hit, so fresh keys need neither a boxed payload nor a constructed map.
type receiptRequest interface {
	draftCreatePayload | localSendPayload | bridgeSendRequest
}

func lookupReceipt[T receiptRequest](st *model.State, key, op string, request *T) (bool, any, error) {
	if key == "" {
		return false, nil, nil
	}
	rec, ok := st.Idempotency[key]
	if !ok {
		return false, nil, nil
	}
	if r, ok := any(request).(*bridgeSendRequest); ok {
		return replayReceipt(rec, op, r.payload())
	}
	return replayReceipt(rec, op, *request)
}

func idempotencyLookup(st *model.State, key, op string, payload any) (bool, any, error) {
	if key == "" {
		return false, nil, nil
	}
	rec, ok := st.Idempotency[key]
	if !ok {
		// Batch fields encode only strings and slices. Other payloads can
		// fail to marshal, and lookup must still return those errors.
		switch payload.(type) {
		case []draftCreateBatchPayloadItem, []sendManyItem:
			return false, nil, nil
		default:
			_, err := payloadHash(payload)
			return false, nil, err
		}
	}
	return replayReceipt(rec, op, payload)
}

func replayReceipt(rec model.IdempotencyRecord, op string, payload any) (bool, any, error) {
	h, err := payloadHash(payload)
	if err != nil {
		return false, nil, err
	}
	if rec.Operation != op || rec.PayloadHash != h {
		return false, nil, cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different payload"}
	}
	if err := pendingReceiptError(rec); err != nil {
		return true, nil, err
	}
	if rec.Failure != nil {
		f := rec.Failure
		hint := f.Hint
		if f.Code == "imap_draft_create_uncertain" {
			hint = withDraftRecoveryHint(hint)
		}
		return true, nil, cliError{exit: f.Exit, code: f.Code, msg: f.Message, hint: hint}
	}
	if len(rec.Response) == 0 {
		return true, map[string]any{"ok": true, "replayed": true}, nil
	}
	if op == "draft.create-many" || op == "message.send-many" {
		var cached batchResultResponse
		if err := json.Unmarshal(rec.Response, &cached); err != nil {
			return false, nil, err
		}
		if op == "draft.create-many" && cached.Source == "imap" {
			return true, draftCreationBatchResult(cached.Results, cached.Success), nil
		}
		if op == "message.send-many" {
			if cached.Failed > 0 {
				cached.exitCode = 1
				if cached.Success > 0 {
					cached.exitCode = 10
				}
			}
			return true, cached, nil
		}
	}
	var out any
	if err := json.Unmarshal(rec.Response, &out); err != nil {
		return false, nil, err
	}
	return true, out, nil
}

func replayBatchItem(cached any, index int) (batchItemResponse, error) {
	raw, err := json.Marshal(cached)
	if err != nil {
		return batchItemResponse{}, err
	}
	var item batchItemResponse
	if err := json.Unmarshal(raw, &item); err != nil {
		return item, err
	}
	item.Index = index
	return item, nil
}

func (a App) loadReceiptState(st *model.State, key, operation string) error {
	if err := a.loadState(key != "", operation, key); err != nil {
		return err
	}
	if err := receiptOperationConflict(st, key, operation); err != nil {
		return err
	}
	return pendingIdempotencyError(st, key, operation)
}
