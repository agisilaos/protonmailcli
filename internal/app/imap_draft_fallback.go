package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

type imapDraftClient interface {
	TLSPolicy() *bridge.TLSPolicy
	AppendDraft(raw string) (string, error)
	DraftMailboxName() (string, error)
	ExamineDraftDestination() error
	SearchUIDs(mailbox, criteria string) ([]string, error)
	MoveUID(srcMailbox, uid, dstMailbox string) error
	Close() error
}

var openBridgeClientFn = func(cfg config.Config, st *model.State, policy *bridge.TLSPolicy) (imapDraftClient, string, string, error) {
	return bridgeClientWithPolicy(cfg, st, "", policy)
}

// APPEND or fallback MOVE can have completed even when its reply is lost. Keep the
// original destination with the error so recovery does not follow a new role.
type draftDestinationUncertainError struct {
	destination string
	cause       error
}

func (e *draftDestinationUncertainError) Error() string { return e.cause.Error() }
func (e *draftDestinationUncertainError) Unwrap() error { return e.cause }

func draftCreationError(err error) cliError {
	var auth cliError
	if errors.As(err, &auth) && auth.code == "auth_missing" {
		return auth
	}
	code := "imap_draft_create_failed"
	hint := ""
	if errors.Is(err, bridge.ErrAppendUncertain) || errors.Is(err, bridge.ErrSMTPDataUncertain) {
		code = "imap_draft_create_uncertain"
		hint = draftRecoveryHint + " The draft may already exist."
		var destinationFailure *draftDestinationUncertainError
		if errors.As(err, &destinationFailure) {
			hint += fmt.Sprintf(" Inspect the original destination mailbox %q even if the Drafts role has moved.", destinationFailure.destination)
		}
	}
	return cliError{exit: 4, code: code, msg: err.Error(), hint: hint}
}

type draftIntentError struct{ cause error }

func (e *draftIntentError) Error() string { return e.cause.Error() }
func (e *draftIntentError) Unwrap() error { return e.cause }

func saveDraftWithFallback(c imapDraftClient, cfg config.Config, st *model.State, username string, to []string, subject, body, raw string, extraHeaders map[string]string, reserve func(string) error) (draftRecord, string, error) {
	mailbox, err := c.DraftMailboxName()
	if err != nil {
		return draftRecord{}, "", err
	}
	if reserve != nil {
		if err := reserve(mailbox); err != nil {
			return draftRecord{}, "", &draftIntentError{cause: err}
		}
	}
	uid, err := c.AppendDraft(raw)
	if err == nil {
		return draftRecord{ID: imapMessageIDForMailbox(mailbox, uid), UID: uid}, "imap_append", nil
	}
	if errors.Is(err, bridge.ErrAppendUncertain) {
		return draftRecord{}, "", &draftDestinationUncertainError{destination: mailbox, cause: fmt.Errorf("%w: APPEND destination %q", err, mailbox)}
	}
	if !errors.Is(err, bridge.ErrAppendRejected) {
		return draftRecord{}, "", err
	}
	if err := c.ExamineDraftDestination(); err != nil {
		return draftRecord{}, "", err
	}
	draft, err := createDraftViaMoveFallback(cfg, st, c.TLSPolicy(), mailbox, username, to, subject, body, strings.TrimSpace(os.Getenv("PMAIL_SMTP_PASSWORD")), extraHeaders)
	if err != nil {
		return draftRecord{}, "", err
	}
	return draft, "smtp_move_fallback", nil
}

func createDraftViaMoveFallback(cfg config.Config, st *model.State, policy *bridge.TLSPolicy, draftsMailbox, username string, to []string, subject, body, envPassword string, extraHeaders map[string]string) (draftRecord, error) {
	_, password, err := resolveBridgeCredentials(cfg, st, "")
	if err != nil {
		if cfg.Bridge.CredentialStore == "keychain" || strings.TrimSpace(envPassword) == "" {
			return draftRecord{}, err
		}
		password = strings.TrimSpace(envPassword)
	}
	token := fmt.Sprintf("pmail-%d", time.Now().UnixNano())
	headers := map[string]string{"X-Pmail-Draft-Token": token}
	for k, v := range extraHeaders {
		headers[k] = v
	}
	if err := smtpSendFn(bridgeSMTPConfig(cfg, username, password, policy), bridge.SendInput{
		From:         username,
		To:           to,
		EnvelopeTo:   []string{username},
		Subject:      subject,
		Body:         body,
		ExtraHeaders: headers,
	}); err != nil {
		return draftRecord{}, err
	}
	c2, _, _, err := openBridgeClientFn(cfg, st, policy)
	if err != nil {
		return draftRecord{}, fmt.Errorf("%w: SMTP accepted fallback; %v", bridge.ErrAppendUncertain, err)
	}
	defer c2.Close()
	var uid string
	for i := 0; i < 10; i++ {
		uids, err := c2.SearchUIDs("INBOX", fmt.Sprintf(`HEADER X-Pmail-Draft-Token "%s"`, escapeSearch(token)))
		if err == nil && len(uids) == 1 {
			uid = uids[len(uids)-1]
			break
		}
		time.Sleep(1 * time.Second)
	}
	if uid == "" {
		return draftRecord{}, fmt.Errorf("%w: SMTP accepted fallback but INBOX identity could not be confirmed", bridge.ErrAppendUncertain)
	}
	if err := c2.MoveUID("INBOX", uid, draftsMailbox); err != nil {
		return draftRecord{}, &draftDestinationUncertainError{destination: draftsMailbox, cause: fmt.Errorf("%w: fallback MOVE from INBOX UID %s to %q did not confirm completion: %v", bridge.ErrAppendUncertain, uid, draftsMailbox, err)}
	}
	draftUIDs, err := c2.SearchUIDs(draftsMailbox, fmt.Sprintf(`HEADER X-Pmail-Draft-Token "%s"`, escapeSearch(token)))
	if err != nil || len(draftUIDs) != 1 {
		return draftRecord{}, &draftDestinationUncertainError{destination: draftsMailbox, cause: fmt.Errorf("%w: fallback moved from INBOX UID %s to %q but destination identity is unconfirmed", bridge.ErrAppendUncertain, uid, draftsMailbox)}
	}
	return draftRecord{ID: imapMessageIDForMailbox(draftsMailbox, draftUIDs[0]), UID: draftUIDs[0]}, nil
}
