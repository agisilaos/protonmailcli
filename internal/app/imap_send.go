package app

import (
	"errors"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func (a App) cmdSendIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageSendFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	uid, err := parseRequiredUID(opts.draftID, "--draft-id")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if err := a.loadReceiptState(st, opts.idempotencyKey, "message.send"); err != nil {
		return nil, false, err
	}
	if err := a.checkStateWriteForReplay(st, "message.send", opts.idempotencyKey); err != nil {
		return nil, false, err
	}
	c, username, password, err := bridgeClient(cfg, st, opts.passwordFile)
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	d, mailbox, err := draftForSend(c, newMessageInspection(g, cfg, st, opts.passwordFile), st, opts.idempotencyKey, "message.send", opts.draftID, uid)
	if err != nil {
		return nil, false, err
	}
	request := bridgeSendRequest{operation: "message.send", draftID: opts.draftID, confirm: opts.confirm, force: opts.force, draft: &d}
	if found, cached, err := request.lookup(st, opts.idempotencyKey); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	if err := a.checkStateWrite(); err != nil {
		return nil, false, err
	}
	if err := validateSendSafety(cfg, isNonInteractiveSend(g, runtimeStdinIsTTY()), opts.confirm, opts.draftID, uid, opts.force); err != nil {
		return nil, false, err
	}
	if g.dryRun {
		return sendPlanResponse{Action: "send", DraftID: imapMessageIDForMailbox(mailbox, uid), WouldSend: true, DryRun: true, SendPath: "smtp", Source: "imap"}, true, nil
	}
	pass := strings.TrimSpace(password)
	payload := request.payload()
	if err := reserveSend(st, opts.idempotencyKey, request.operation, payload, imapMessageIDForMailbox(mailbox, uid), a.checkpoint); err != nil {
		return nil, false, err
	}
	err = bridge.Send(bridgeSMTPConfig(cfg, username, pass, c.TLSPolicy()), bridge.SendInput{From: username, To: d.To, Subject: d.Subject, Body: d.Body, ExtraHeaders: draftThreadHeaders(d)})
	if err != nil {
		return nil, false, messageSendFailure(err, imapMessageIDForMailbox(mailbox, uid), opts.idempotencyKey != "")
	}
	resp := struct {
		Sent     bool   `json:"sent"`
		DraftID  string `json:"draftId"`
		SendPath string `json:"sendPath,omitempty"`
		Source   string `json:"source"`
		SentAt   string `json:"sentAt"`
	}{Sent: true, DraftID: imapMessageIDForMailbox(mailbox, uid), SendPath: "smtp", Source: "imap", SentAt: time.Now().UTC().Format(time.RFC3339)}
	if err := completeSend(st, opts.idempotencyKey, request.operation, payload, resp, resp.DraftID, a.checkpoint); err != nil {
		failure := sendCheckpointError(err, "SMTP accepted "+resp.DraftID+" but its receipt could not be saved")
		return resp, false, failure
	}
	return resp, false, nil
}

type bridgeSendRequest struct {
	operation string
	draftID   string
	confirm   string
	force     bool
	draft     *bridge.DraftMessage
}

func (r *bridgeSendRequest) lookup(st *model.State, key string) (bool, any, error) {
	return lookupReceipt(st, key, r.operation, r)
}

func (r bridgeSendRequest) payload() map[string]any {
	d := r.draft
	payload := map[string]any{
		"draftId": r.draftID, "confirm": r.confirm,
		"to": d.To, "subject": d.Subject, "body": d.Body,
		"headers": draftThreadHeaders(*d),
	}
	// Single-send receipts include force even when false. Item receipts omit it.
	if r.operation == "message.send" {
		payload["force"] = r.force
	}
	return payload
}

// A lost final DATA reply can follow acceptance even without a receipt key.
// Keyed attempts also retain their conservative pending-record behavior.
func messageSendFailure(err error, draftID string, keyed bool) cliError {
	if !keyed && !errors.Is(err, bridge.ErrSMTPDataUncertain) {
		return cliError{exit: 4, code: "send_failed", msg: err.Error()}
	}
	failure := pendingSendError("send attempt for " + draftID + " did not confirm delivery: " + err.Error())
	if !keyed {
		failure.hint = "Do not retry automatically. Inspect delivery for this draft before deciding whether another send is needed. Unkeyed sends have no durable replay protection."
	}
	return failure
}

func sendCheckpointError(err error, message string) error {
	if errors.Is(err, store.ErrCheckpointUncertain) {
		var failure cliError
		if errors.As(err, &failure) {
			context, _, _ := strings.Cut(message, " but its receipt")
			failure.msg = context + ". The receipt was published, but its durability could not be confirmed"
			return errors.Join(failure, err)
		}
	}
	return pendingSendError(message + ": " + err.Error())
}
