package app

import (
	"fmt"
	"strings"

	"protonmailcli/internal/model"
)

const draftRecoveryHint = "Inspect INBOX and Drafts before retrying."

// Receipt text is historical, but the possible fallback location is unchanged.
func withDraftRecoveryHint(text string) string {
	if strings.Contains(text, draftRecoveryHint) {
		return text
	}
	return strings.TrimSpace(text + " " + draftRecoveryHint)
}

func pendingDraftError(destination string) cliError {
	hint := draftRecoveryHint
	if destination != "" {
		hint += fmt.Sprintf(" Inspect the original destination mailbox %q even if the Drafts role has moved.", destination)
	}
	return cliError{exit: 4, code: "imap_draft_create_uncertain", msg: "draft creation has an unfinished recovery record", hint: hint + " Keep this key and state until you reconcile every batch item. Only after confirming absence from both mailboxes, use a new key for missing drafts."}
}

func pendingSendError(detail string) cliError {
	return cliError{exit: 4, code: "imap_send_uncertain", msg: detail, hint: "Do not retry automatically. Inspect delivery before retrying; keep this key and state and reconcile every batch item."}
}

// Pending recovery must remain visible even when the backend is unavailable.
func pendingIdempotencyError(st *model.State, key, op string) error {
	if key == "" {
		return nil
	}
	rec, ok := st.Idempotency[key]
	if !ok || rec.Operation != op {
		return nil
	}
	return pendingReceiptError(rec)
}

func pendingReceiptError(rec model.IdempotencyRecord) error {
	if rec.Status == "" || rec.Status == "complete" {
		return nil
	}
	op := rec.Operation
	if op == "message.send" || op == "message.send-many" || op == "imap.message.send-item" {
		detail := "send has an unfinished recovery record"
		if sourceID := strings.TrimSpace(rec.SourceID); isQualifiedIMAPID(sourceID) {
			if mailbox, uid, err := parseMailboxUID(sourceID, ""); err == nil {
				detail = "send for " + imapMessageIDForMailbox(mailbox, uid) + " has an unfinished recovery record"
			}
		}
		return pendingSendError(detail)
	}
	return pendingDraftError(rec.DraftDestination)
}
