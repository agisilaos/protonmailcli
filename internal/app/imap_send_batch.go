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

func (a App) cmdSendManyIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageSendManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send-many", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	if err := a.checkBatchKey(st, opts.idempotencyKey, "message.send-many"); err != nil {
		return nil, false, err
	}
	items, err := loadBatchManifest[sendManyItem](a.Stdin, opts.file, opts.fromStdin)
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
	if err := a.checkSendItems(st, items, opts.idempotencyKey, g.dryRun); err != nil {
		return nil, false, err
	}
	b := imapBatch{app: a, cfg: cfg, state: st, options: g, key: opts.idempotencyKey}
	defer b.close()
	if opts.idempotencyKey != "" {
		if err := b.connect(opts.passwordFile); err != nil {
			return nil, false, err
		}
		if !g.dryRun {
			if err := reserveSend(st, opts.idempotencyKey, "message.send-many", items, "", a.checkpoint); err != nil {
				return nil, false, err
			}
		}
	}

	b.result = newBatchResult("imap", len(items))
	for i, it := range items {
		if err := b.sendItem(i, it, opts.passwordFile); err != nil {
			return b.result, false, err
		}
	}
	b.result.finish(1)
	if !g.dryRun {
		if err := completeSend(st, opts.idempotencyKey, "message.send-many", items, b.result, "", a.checkpoint); err != nil {
			return b.result, false, sendCheckpointError(err, "batch result receipt could not be saved")
		}
	}
	return b.result, false, nil
}

func (a App) checkSendItems(st *model.State, items []sendManyItem, key string, dryRun bool) error {
	for _, item := range items {
		if err := pendingIdempotencyError(st, item.IdempotencyKey, "imap.message.send-item"); err != nil {
			return err
		}
	}
	replayOperation, replayKeys := "message.send-many", []string{key}
	if key == "" {
		replayOperation = "imap.message.send-item"
		replayKeys = make([]string, 0, len(items))
		for _, item := range items {
			replayKeys = append(replayKeys, item.IdempotencyKey)
		}
	}
	return a.checkBatchStateWrite(st, dryRun, replayOperation, replayKeys...)
}

func (b *imapBatch) sendItem(i int, it sendManyItem, passwordFile string) error {
	st, cfg, g := b.state, b.cfg, b.options
	if strings.TrimSpace(it.ConfirmSend) == "" {
		b.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing confirm_send", DraftID: it.DraftID})
		return nil
	}
	uid, err := parseUID(it.DraftID)
	if err != nil {
		b.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "invalid draft_id"})
		return nil
	}
	if it.IdempotencyKey != "" && it.IdempotencyKey == b.key {
		b.result.add(batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: "idempotency_conflict", Error: "item and command idempotency keys must be distinct"})
		return nil
	}
	if err := receiptOperationConflict(st, it.IdempotencyKey, "imap.message.send-item"); err != nil {
		b.result.add(batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: "idempotency_conflict", Error: err.Error()})
		return nil
	}
	if err := b.connect(passwordFile); err != nil {
		return err
	}
	d, mailbox, err := draftForSend(b.client, newMessageInspection(g, cfg, st, passwordFile), st, it.IdempotencyKey, "imap.message.send-item", it.DraftID, uid)
	if err != nil {
		b.result.add(batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "validation_error"), Error: err.Error()})
		return nil
	}
	request := bridgeSendRequest{operation: "imap.message.send-item", draftID: it.DraftID, confirm: it.ConfirmSend, draft: &d}
	if found, cached, err := request.lookup(st, it.IdempotencyKey); err != nil {
		if errorCodeFromErr(err, "") == "imap_send_uncertain" {
			return err
		}
		b.result.add(batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()})
		return nil
	} else if found {
		return b.replay(cached, i)
	}
	if b.key != "" || it.IdempotencyKey != "" {
		if err := b.app.checkStateWrite(); err != nil {
			return err
		}
	}
	if err := validateSendSafety(cfg, isNonInteractiveSend(g, b.app.stdinIsTTY()), it.ConfirmSend, it.DraftID, uid, false); err != nil {
		code := errorCodeFromErr(err, "confirmation_required")
		b.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: code, Error: code, DraftID: it.DraftID})
		return nil
	}
	draftID := imapMessageIDForMailbox(mailbox, uid)
	if g.dryRun {
		b.result.add(batchItemResponse{Index: i, OK: true, DraftID: draftID, DryRun: true, SendPath: "smtp"})
		return nil
	}
	return b.dispatchSend(i, it, draftID, request)
}

func (b *imapBatch) dispatchSend(i int, it sendManyItem, draftID string, request bridgeSendRequest) error {
	st, d := b.state, *request.draft
	payload := request.payload()
	if err := reserveSend(st, it.IdempotencyKey, request.operation, payload, draftID, b.app.checkpoint); err != nil {
		failure := cliError{exit: 1, code: "state_save_failed", msg: err.Error()}
		_ = errors.As(err, &failure)
		failure.msg = fmt.Sprintf("batch item %d (%s) was not dispatched: %s", i, draftID, failure.msg)
		failure.hint = "Do not rerun the whole manifest. Keep the earlier outcomes in data.results and reconcile them before retrying only undispatched rows. " + failure.hint
		return failure
	}
	if err := smtpSendFn(bridgeSMTPConfig(b.cfg, b.username, strings.TrimSpace(b.password), b.client.TLSPolicy()), bridge.SendInput{From: b.username, To: d.To, Subject: d.Subject, Body: d.Body, ExtraHeaders: draftThreadHeaders(d)}); err != nil {
		keyed := b.key != "" || it.IdempotencyKey != ""
		failure := messageSendFailure(err, draftID, keyed)
		if failure.code == "imap_send_uncertain" {
			b.result.add(batchItemResponse{Index: i, ErrorCode: failure.code, Error: failure.msg, DraftID: draftID})
			return failure
		}
		b.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: failure.code, Error: failure.msg, DraftID: it.DraftID})
		return nil
	}
	result := batchItemResponse{Index: i, OK: true, DraftID: draftID, SendPath: "smtp", SentAt: time.Now().UTC().Format(time.RFC3339)}
	b.result.add(result)

	if err := completeSend(st, it.IdempotencyKey, request.operation, payload, result, result.DraftID, b.app.checkpoint); err != nil {
		failure := pendingSendError(fmt.Sprintf("SMTP accepted batch item %d (%s) but its receipt could not be saved: %v", i, result.DraftID, err))
		if errors.Is(err, store.ErrCheckpointUncertain) {
			failure.msg = fmt.Sprintf("Receipt for accepted batch item %d (%s) was published, but its durability could not be confirmed", i, result.DraftID)
			failure.hint += " Keep the reported results. Skip confirmed sends when recovering any remaining rows."
			if b.key != "" {
				failure.hint += " The command key remains pending."
			}
		}
		return failure
	}
	return nil
}
