package app

import (
	"errors"
	"io"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdFollowUpIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageFollowUpFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message follow-up", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	mailbox, uid, err := parseMailboxUID(opts.msgID, "INBOX")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "--message-id required"}
	}
	if err := a.loadReceiptState(st, opts.idempotencyKey, "message.follow-up"); err != nil {
		return nil, false, err
	}
	if err := a.checkStateWriteForReplay(st, "message.follow-up", opts.idempotencyKey); err != nil {
		return nil, false, err
	}
	c, username, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	orig, err := followUpSource(c, st, opts.idempotencyKey, mailbox, uid)
	if err != nil {
		return nil, false, err
	}
	draft, err := prepareFollowUp(a.Stdin, orig, username, opts)
	if err != nil {
		return nil, false, err
	}
	buildPayload := func() map[string]any {
		return map[string]any{
			"messageId":  imapMessagePayloadID(mailbox, uid),
			"to":         draft.message.To,
			"subject":    draft.message.Subject,
			"body":       draft.message.Body,
			"inReplyTo":  draft.inReplyTo,
			"references": draft.references,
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
			To:              draft.message.To,
			Subject:         draft.message.Subject,
			WouldCreate:     true,
			DryRun:          true,
			Source:          "imap",
			ThreadInReplyTo: draft.inReplyTo,
			References:      draft.references,
		}, true, nil
	}
	payload := buildPayload()
	sourceID := imapMessageIDForMailbox(mailbox, uid)
	created, err := a.createIMAPDraft(c, cfg, st, draftCreation{
		message: draft.message, key: opts.idempotencyKey, operation: "message.follow-up", payload: payload, sourceID: sourceID,
	})
	if err != nil {
		return nil, false, err
	}
	resp := messageFollowUpResponse{Draft: created.Draft, CreatePath: created.CreatePath, Source: created.Source, ThreadInReplyTo: draft.inReplyTo, References: draft.references}
	return resp, false, completeDraft(st, opts.idempotencyKey, "message.follow-up", payload, resp, nil, sourceID, a.checkpoint)
}

type threadedDraft struct {
	message    bridge.SendInput
	inReplyTo  string
	references []string
}

func prepareFollowUp(stdin io.Reader, orig bridge.DraftMessage, username string, opts *imapMessageFollowUpFlags) (threadedDraft, error) {
	recipients := []string(opts.to)
	if len(recipients) == 0 {
		recipients = imapFollowUpRecipients(orig.From, orig.To, username)
	}
	if len(recipients) == 0 {
		return threadedDraft{}, cliError{exit: 2, code: "validation_error", msg: "could not resolve recipients; pass --to"}
	}
	bodyText, err := loadBody(stdin, opts.body, opts.bodyFile, opts.stdinBody)
	if err != nil {
		return threadedDraft{}, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	followSubject := followUpSubject(opts.subject, orig.Subject)
	inReplyTo, refs := threadHeaders(orig.MessageID, orig.References)
	if inReplyTo == "" {
		return threadedDraft{}, cliError{exit: 2, code: "validation_error", msg: "message has no Message-ID; cannot create threaded follow-up"}
	}
	headers := map[string]string{"In-Reply-To": inReplyTo, "References": strings.Join(refs, " ")}
	if err := bridge.ValidateMessageHeaders(username, recipients, followSubject, headers); err != nil {
		return threadedDraft{}, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	return threadedDraft{
		message:   bridge.SendInput{From: username, To: recipients, Subject: followSubject, Body: bodyText, ExtraHeaders: headers},
		inReplyTo: inReplyTo, references: refs,
	}, nil
}

func followUpSource(c *bridge.IMAPClient, st *model.State, key, mailbox, uid string) (bridge.DraftMessage, error) {
	if err := validateLegacyFollowUpSource(c, st, key, mailbox); err != nil {
		return bridge.DraftMessage{}, err
	}
	orig, err := c.GetMessage(mailbox, uid)
	if errors.Is(err, bridge.ErrMessageNotFound) {
		return bridge.DraftMessage{}, cliError{exit: 5, code: "not_found", msg: "message not found"}
	}
	if err != nil {
		return bridge.DraftMessage{}, cliError{exit: 4, code: "imap_message_fetch_failed", msg: err.Error()}
	}
	return orig, nil
}
