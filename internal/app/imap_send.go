package app

import (
	"errors"
	"fmt"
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
	if err := a.loadState(opts.idempotencyKey != "", "message.send", opts.idempotencyKey); err != nil {
		return nil, false, err
	}
	if err := receiptOperationConflict(st, opts.idempotencyKey, "message.send"); err != nil {
		return nil, false, err
	}
	if err := pendingIdempotencyError(st, opts.idempotencyKey, "message.send"); err != nil {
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

func (a App) cmdSendManyIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageSendManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send-many", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	if opts.idempotencyKey != "" {
		if err := a.loadState(true, "message.send-many", opts.idempotencyKey); err != nil {
			return nil, false, err
		}
		if err := receiptOperationConflict(st, opts.idempotencyKey, "message.send-many"); err != nil {
			return nil, false, err
		}
		if err := pendingIdempotencyError(st, opts.idempotencyKey, "message.send-many"); err != nil {
			return nil, false, err
		}
	}
	items, err := loadBatchManifest[sendManyItem](opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if opts.idempotencyKey == "" {
		var keys []string
		for _, item := range items {
			if item.IdempotencyKey != "" {
				keys = append(keys, item.IdempotencyKey)
			}
		}
		if err := a.loadState(len(keys) > 0, "imap.message.send-item", keys...); err != nil {
			return nil, false, err
		}
	}
	if found, cached, err := idempotencyLookup(st, opts.idempotencyKey, "message.send-many", items); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	for _, item := range items {
		if err := pendingIdempotencyError(st, item.IdempotencyKey, "imap.message.send-item"); err != nil {
			return nil, false, err
		}
	}
	replayOperation, replayKeys := "message.send-many", []string{opts.idempotencyKey}
	if opts.idempotencyKey == "" {
		replayOperation = "imap.message.send-item"
		replayKeys = make([]string, 0, len(items))
		for _, item := range items {
			replayKeys = append(replayKeys, item.IdempotencyKey)
		}
	}
	if err := a.checkBatchStateWrite(st, g.dryRun, replayOperation, replayKeys...); err != nil {
		return nil, false, err
	}
	// Unkeyed batches can reject every row before needing a connection.
	var c *bridge.IMAPClient
	var username string
	var password string
	ensureClient := func() error {
		if c != nil {
			return nil
		}
		client, user, pass, err := bridgeClient(cfg, st, opts.passwordFile)
		if err != nil {
			return err
		}
		c = client
		username = user
		password = pass
		return nil
	}
	defer func() {
		if c != nil {
			_ = c.Close()
		}
	}()

	if opts.idempotencyKey != "" {
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		if !g.dryRun {
			if err := reserveSend(st, opts.idempotencyKey, "message.send-many", items, "", a.checkpoint); err != nil {
				return nil, false, err
			}
		}
	}
	results := make([]batchItemResponse, 0, len(items))
	success := 0
	batchResult := func() batchResultResponse {
		return batchResultResponse{Results: results, Count: len(results), Success: success, Failed: len(results) - success, Source: "imap"}
	}
	for i, it := range items {
		if strings.TrimSpace(it.ConfirmSend) == "" {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing confirm_send", DraftID: it.DraftID})
			continue
		}
		uid, err := parseUID(it.DraftID)
		if err != nil {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "invalid draft_id"})
			continue
		}
		if it.IdempotencyKey != "" && it.IdempotencyKey == opts.idempotencyKey {
			results = append(results, batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: "idempotency_conflict", Error: "item and command idempotency keys must be distinct"})
			continue
		}
		if err := receiptOperationConflict(st, it.IdempotencyKey, "imap.message.send-item"); err != nil {
			results = append(results, batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: "idempotency_conflict", Error: err.Error()})
			continue
		}
		if err := ensureClient(); err != nil {
			return batchResult(), false, err
		}
		d, mailbox, err := draftForSend(c, newMessageInspection(g, cfg, st, opts.passwordFile), st, it.IdempotencyKey, "imap.message.send-item", it.DraftID, uid)
		if err != nil {
			results = append(results, batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "validation_error"), Error: err.Error()})
			continue
		}
		request := bridgeSendRequest{operation: "imap.message.send-item", draftID: it.DraftID, confirm: it.ConfirmSend, draft: &d}
		if found, cached, err := request.lookup(st, it.IdempotencyKey); err != nil {
			if errorCodeFromErr(err, "") == "imap_send_uncertain" {
				return batchResult(), false, err
			}
			results = append(results, batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()})
			continue
		} else if found {
			item, err := replayBatchItem(cached, i)
			if err != nil {
				return batchResult(), false, err
			}
			results = append(results, item)
			if item.OK {
				success++
			}
			continue
		}
		if opts.idempotencyKey != "" || it.IdempotencyKey != "" {
			if err := a.checkStateWrite(); err != nil {
				return batchResult(), false, err
			}
		}
		if err := validateSendSafety(cfg, isNonInteractiveSend(g, runtimeStdinIsTTY()), it.ConfirmSend, it.DraftID, uid, false); err != nil {
			code := errorCodeFromErr(err, "confirmation_required")
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: code, Error: code, DraftID: it.DraftID})
			continue
		}
		if g.dryRun {
			results = append(results, batchItemResponse{Index: i, OK: true, DraftID: imapMessageIDForMailbox(mailbox, uid), DryRun: true, SendPath: "smtp"})
			success++
			continue
		}
		payload := request.payload()
		if err := reserveSend(st, it.IdempotencyKey, request.operation, payload, imapMessageIDForMailbox(mailbox, uid), a.checkpoint); err != nil {
			failure := cliError{exit: 1, code: "state_save_failed", msg: err.Error()}
			_ = errors.As(err, &failure)
			failure.msg = fmt.Sprintf("batch item %d (%s) was not dispatched: %s", i, imapMessageIDForMailbox(mailbox, uid), failure.msg)
			failure.hint = "Do not rerun the whole manifest. Keep the earlier outcomes in data.results and reconcile them before retrying only undispatched rows. " + failure.hint
			return batchResult(), false, failure
		}
		if err := smtpSendFn(bridgeSMTPConfig(cfg, username, strings.TrimSpace(password), c.TLSPolicy()), bridge.SendInput{From: username, To: d.To, Subject: d.Subject, Body: d.Body, ExtraHeaders: draftThreadHeaders(d)}); err != nil {
			keyed := opts.idempotencyKey != "" || it.IdempotencyKey != ""
			failure := messageSendFailure(err, imapMessageIDForMailbox(mailbox, uid), keyed)
			if failure.code == "imap_send_uncertain" {
				results = append(results, batchItemResponse{Index: i, ErrorCode: failure.code, Error: failure.msg, DraftID: imapMessageIDForMailbox(mailbox, uid)})
				resp := batchResult()
				return resp, false, failure
			}
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: failure.code, Error: failure.msg, DraftID: it.DraftID})
			continue
		}
		result := batchItemResponse{Index: i, OK: true, DraftID: imapMessageIDForMailbox(mailbox, uid), SendPath: "smtp", SentAt: time.Now().UTC().Format(time.RFC3339)}
		results = append(results, result)
		success++
		if err := completeSend(st, it.IdempotencyKey, request.operation, payload, result, result.DraftID, a.checkpoint); err != nil {
			failure := pendingSendError(fmt.Sprintf("SMTP accepted batch item %d (%s) but its receipt could not be saved: %v", i, result.DraftID, err))
			if errors.Is(err, store.ErrCheckpointUncertain) {
				failure.msg = fmt.Sprintf("Receipt for accepted batch item %d (%s) was published, but its durability could not be confirmed", i, result.DraftID)
				failure.hint += " Keep the reported results. Skip confirmed sends when recovering any remaining rows."
				if opts.idempotencyKey != "" {
					failure.hint += " The command key remains pending."
				}
			}
			return batchResult(), false, failure
		}
	}
	resp := batchResult()
	if success == 0 && len(results) > 0 {
		resp.exitCode = 1
	} else if success > 0 && (len(results)-success) > 0 {
		resp.exitCode = 10
	}
	if !g.dryRun {
		if err := completeSend(st, opts.idempotencyKey, "message.send-many", items, resp, "", a.checkpoint); err != nil {
			return resp, false, sendCheckpointError(err, "batch result receipt could not be saved")
		}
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
