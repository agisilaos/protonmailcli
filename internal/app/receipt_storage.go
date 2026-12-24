package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"time"
	"unicode/utf8"

	"protonmailcli/internal/model"
)

func idempotencyStore(st *model.State, key, op string, payload, response any) error {
	if key == "" {
		return nil
	}
	h, err := payloadHash(payload)
	if err != nil {
		return err
	}
	b, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if st.Idempotency == nil {
		st.Idempotency = map[string]model.IdempotencyRecord{}
	}
	record := model.IdempotencyRecord{Operation: op, PayloadHash: h, Response: b, CreatedAt: time.Now().UTC()}
	if rows, ok := payload.([]draftCreateBatchPayloadItem); ok {
		for i, row := range rows {
			if row.BodyFileFingerprint == unusedDraftBodyFingerprint {
				if record.SkippedDraftBodies == nil {
					record.SkippedDraftBodies = make(map[int]bool)
				}
				record.SkippedDraftBodies[i] = true
			}
		}
	}
	st.Idempotency[key] = record
	return nil
}

func payloadHash(v any) (string, error) {
	// JSON replaces malformed UTF-8. Preserve its original bytes in a distinct
	// representation while keeping existing text-only receipt hashes stable.
	switch payload := v.(type) {
	case draftCreatePayload:
		if !utf8.ValidString(payload.Body) {
			v = map[string]any{"to": payload.To, "subject": payload.Subject, "body": rawBodyFingerprint(payload.Body)}
		}
	case localSendPayload:
		if !utf8.ValidString(payload.Body) {
			v = map[string]any{"draftId": payload.DraftID, "to": payload.To, "subject": payload.Subject, "body": rawBodyFingerprint(payload.Body)}
		}
	case map[string]any:
		if body, ok := payload["body"].(string); ok && !utf8.ValidString(body) {
			copy := maps.Clone(payload)
			copy["body"] = rawBodyFingerprint(body)
			v = copy
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

type bodyFingerprint struct {
	SHA256 string `json:"sha256"`
}

func rawBodyFingerprint(body string) bodyFingerprint {
	sum := sha256.Sum256([]byte(body))
	return bodyFingerprint{SHA256: hex.EncodeToString(sum[:])}
}
