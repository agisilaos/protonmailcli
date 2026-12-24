package app

import (
	"errors"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdFollowUpIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageFollowUpFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message follow-up", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	mailbox, uid, err := parseMailboxUID(opts.msgID, "INBOX")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "--message-id required"}
	}
	if err := a.loadState(opts.idempotencyKey != "", "message.follow-up", opts.idempotencyKey); err != nil {
		return nil, false, err
	}
	if err := receiptOperationConflict(st, opts.idempotencyKey, "message.follow-up"); err != nil {
		return nil, false, err
	}
	if err := pendingIdempotencyError(st, opts.idempotencyKey, "message.follow-up"); err != nil {
		return nil, false, err
	}
	if err := a.checkStateWriteForReplay(st, "message.follow-up", opts.idempotencyKey); err != nil {
		return nil, false, err
	}
	c, username, _, err := bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	if err := validateLegacyFollowUpSource(c, st, opts.idempotencyKey, mailbox); err != nil {
		return nil, false, err
	}
	orig, err := c.GetMessage(mailbox, uid)
	if errors.Is(err, bridge.ErrMessageNotFound) {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
	}
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_message_fetch_failed", msg: err.Error()}
	}
	recipients := []string(opts.to)
	if len(recipients) == 0 {
		recipients = imapFollowUpRecipients(orig.From, orig.To, username)
	}
	if len(recipients) == 0 {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "could not resolve recipients; pass --to"}
	}
	bodyText, err := loadBody(opts.body, opts.bodyFile, opts.stdinBody)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	followSubject := followUpSubject(opts.subject, orig.Subject)
	inReplyTo, refs := threadHeaders(orig.MessageID, orig.References)
	if inReplyTo == "" {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "message has no Message-ID; cannot create threaded follow-up"}
	}
	if err := bridge.ValidateMessageHeaders(username, recipients, followSubject, map[string]string{"In-Reply-To": inReplyTo, "References": strings.Join(refs, " ")}); err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	buildPayload := func() map[string]any {
		return map[string]any{
			"messageId":  imapMessagePayloadID(mailbox, uid),
			"to":         recipients,
			"subject":    followSubject,
			"body":       bodyText,
			"inReplyTo":  inReplyTo,
			"references": refs,
		}
	}
	if found, cached, err := followUpIdempotencyLookup(st, opts.idempotencyKey, mailbox, uid, buildPayload); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	if err := a.checkStateWrite(); err != nil {
		return nil, false, err
	}
	if g.dryRun {
		if err := c.ExamineDraftDestination(); err != nil {
			return nil, false, draftCreationError(err)
		}
		return messageFollowUpPlanResponse{
			Action:          "follow_up",
			MessageID:       imapMessageIDForMailbox(mailbox, uid),
			To:              recipients,
			Subject:         followSubject,
			WouldCreate:     true,
			DryRun:          true,
			Source:          "imap",
			ThreadInReplyTo: inReplyTo,
			References:      refs,
		}, true, nil
	}
	payload := buildPayload()
	extraHeaders := map[string]string{
		"In-Reply-To": inReplyTo,
		"References":  strings.Join(refs, " "),
	}
	raw := bridge.BuildRawMessageWithHeaders(username, recipients, followSubject, bodyText, extraHeaders)
	reserve := func(destination string) error {
		return reserveDraft(st, opts.idempotencyKey, "message.follow-up", payload, destination, a.checkpoint)
	}
	saved, createPath, err := saveDraftWithFallback(c, cfg, st, username, recipients, followSubject, bodyText, raw, extraHeaders, reserve)
	var intentErr *draftIntentError
	if errors.As(err, &intentErr) {
		return nil, false, intentErr.cause
	}
	if err != nil {
		failure := draftCreationError(err)
		if err := completeDraft(st, opts.idempotencyKey, "message.follow-up", payload, nil, &failure, imapMessageIDForMailbox(mailbox, uid), a.checkpoint); err != nil {
			return nil, false, err
		}
		return nil, false, failure
	}
	resp := messageFollowUpResponse{
		Draft: draftRecord{
			ID:      saved.ID,
			UID:     saved.UID,
			To:      recipients,
			Subject: followSubject,
			Body:    bodyText,
		},
		CreatePath:      createPath,
		Source:          "imap",
		ThreadInReplyTo: inReplyTo,
		References:      refs,
	}
	if err := completeDraft(st, opts.idempotencyKey, "message.follow-up", payload, resp, nil, imapMessageIDForMailbox(mailbox, uid), a.checkpoint); err != nil {
		return resp, false, err
	}
	return resp, false, nil
}
