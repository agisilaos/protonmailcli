package app

import (
	"errors"
	"fmt"
	"sync"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func (a App) cmdDraftCreateManyIMAP(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPDraftCreateManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "draft create-many", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	if opts.idempotencyKey != "" {
		if err := a.loadState(true, "draft.create-many", opts.idempotencyKey); err != nil {
			return nil, false, err
		}
		if rec, ok := st.Idempotency[opts.idempotencyKey]; ok && rec.Operation != "draft.create-many" {
			return nil, false, cliError{exit: 6, code: "idempotency_conflict", msg: "idempotency key already used with different operation"}
		}
		if err := pendingIdempotencyError(st, opts.idempotencyKey, "draft.create-many"); err != nil {
			return nil, false, err
		}
	}
	items, err := loadBatchManifest[draftCreateItem](opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	var itemKeys []string
	if opts.idempotencyKey == "" {
		keyed := false
		for _, item := range items {
			itemKeys = append(itemKeys, item.IdempotencyKey)
			keyed = keyed || item.IdempotencyKey != ""
		}
		if err := a.loadState(keyed, "imap.draft.create-item", itemKeys...); err != nil {
			return nil, false, err
		}
	}
	_, replay := st.Idempotency[opts.idempotencyKey]
	// A completed command receipt takes precedence over its item records.
	// Without one, report unfinished items before consuming any body source.
	if opts.idempotencyKey == "" || !replay {
		for _, item := range items {
			if err := pendingIdempotencyError(st, item.IdempotencyKey, "imap.draft.create-item"); err != nil {
				return nil, false, err
			}
		}
	}
	var dispatchWriteErr error
	if opts.idempotencyKey == "" {
		dispatchWriteErr = a.checkBatchStateWrite(st, g.dryRun, "imap.draft.create-item", itemKeys...)
	} else {
		dispatchWriteErr = a.checkStateWrite()
	}
	var c *bridge.IMAPClient
	var username string
	defer func() {
		if c != nil {
			_ = c.Close()
		}
	}()

	var payload []draftCreateBatchPayloadItem
	var batch *preparedDraftBatch
	if opts.idempotencyKey != "" {
		batch, err = prepareDraftBatch(items, st, opts.idempotencyKey)
		if err != nil {
			return nil, false, cliError{exit: 1, code: "batch_snapshot_failed", msg: err.Error()}
		}
		defer func() {
			if err := batch.close(); err != nil {
				fmt.Fprintf(runtimeStderr, "warning: draft snapshot cleanup failed: %v\n", err)
			}
		}()
		payload = batch.payload
	}
	if found, cached, err := idempotencyLookup(st, opts.idempotencyKey, "draft.create-many", payload); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	batchReserved := false
	dispatched := false
	examineDestination := sync.OnceValue(func() error { return c.ExamineDraftDestination() })
	results := make([]batchItemResponse, 0, len(items))
	success := 0
	for i, it := range items {
		if len(it.To) == 0 {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing to"})
			continue
		}
		if err := draftItemKeyConflict(st, it.IdempotencyKey, opts.idempotencyKey); err != nil {
			results = append(results, batchItemResponse{Index: i, ErrorCode: "idempotency_conflict", Error: err.Error()})
			continue
		}
		var b string
		var err error
		switch {
		case batch == nil || it.BodyFile == "":
			b, err = loadDraftItemBody(it)
		case batch.payload[i].bodyError != nil:
			err = batch.payload[i].bodyError
		default:
			b, err = batch.readSnapshotBody(i)
			if err != nil {
				hint := "Restore temporary storage and retry with the same batch key."
				if batchReserved {
					hint = "The batch key remains pending. Keep the key and state, and reconcile the preceding rows in INBOX and Drafts before retrying missing drafts."
				}
				return draftCreationBatchResult(results, success), false, cliError{
					exit: 1, code: "batch_snapshot_failed", msg: fmt.Sprintf("read private draft snapshot for item %d: %v", i, err), hint: hint,
				}
			}
		}
		if err != nil {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()})
			continue
		}
		from := effectiveBridgeUsername(cfg, st)
		if err := bridge.ValidateMessageHeaders(from, it.To, it.Subject, nil); err != nil {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()})
			continue
		}
		payload := draftCreatePayload{To: it.To, Subject: it.Subject, Body: b}
		if found, cached, err := payload.lookup(st, it.IdempotencyKey, "imap.draft.create-item"); err != nil {
			results = append(results, batchItemResponse{Index: i, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()})
			continue
		} else if found {
			item, err := replayBatchItem(cached, i)
			if err != nil {
				return draftCreationBatchResult(results, success), false, err
			}
			results = append(results, item)
			if item.OK {
				success++
			}
			continue
		}
		if c == nil {
			if dispatchWriteErr != nil {
				return draftCreationBatchResult(results, success), false, dispatchWriteErr
			}
			client, user, _, err := bridgeClient(cfg, st, "")
			if err != nil {
				return draftCreationBatchResult(results, success), false, err
			}
			c, username = client, user
		}
		if g.dryRun {
			if err := examineDestination(); err != nil {
				failure := draftCreationError(err)
				results = append(results, batchItemResponse{Index: i, ErrorCode: failure.code, Error: failure.msg})
				continue
			}
			results = append(results, batchItemResponse{Index: i, OK: true, DryRun: true, To: it.To, Subject: it.Subject})
			success++
			continue
		}
		raw := bridge.BuildRawMessage(username, it.To, it.Subject, b)
		reserve := func(destination string) error {
			if batch != nil && !batchReserved {
				if err := reserveDraft(st, opts.idempotencyKey, "draft.create-many", batch.payload, destination, a.checkpoint); err != nil {
					return err
				}
				batchReserved = true
			}
			if err := reserveDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, destination, a.checkpoint); err != nil {
				return err
			}
			dispatched = true
			return nil
		}
		saved, createPath, err := saveDraftWithFallback(c, cfg, st, username, it.To, it.Subject, b, raw, nil, reserve)
		var intentErr *draftIntentError
		if errors.As(err, &intentErr) {
			message := fmt.Sprintf("could not save draft intent for batch row %d. This row was not dispatched", i)
			if batchReserved {
				message += ". The batch key remains pending"
			}
			return draftCreationBatchResult(results, success), false, draftBatchCheckpointError(intentErr.cause, message)
		}
		if err != nil {
			failure := draftCreationError(err)
			results = append(results, batchItemResponse{Index: i, ErrorCode: failure.code, Error: failure.msg})
			if saveErr := completeDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, nil, &failure, "", a.checkpoint); saveErr != nil {
				message := fmt.Sprintf("could not save the %s outcome for draft batch row %d", failure.code, i)
				return draftCreationBatchResult(results, success), false, draftBatchCheckpointError(saveErr, message)
			}
			continue
		}
		result := batchItemResponse{Index: i, OK: true, DraftID: saved.ID, UID: saved.UID, CreatePath: createPath}
		results = append(results, result)
		success++
		if err := completeDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, result, nil, "", a.checkpoint); err != nil {
			message := fmt.Sprintf("created draft %s for batch row %d, but its receipt could not be saved", saved.ID, i)
			return draftCreationBatchResult(results, success), false, draftBatchCheckpointError(err, message)
		}
	}
	resp := draftCreationBatchResult(results, success)
	if !g.dryRun {
		if err := completeDraft(st, opts.idempotencyKey, "draft.create-many", payload, resp, nil, "", a.checkpoint); err != nil {
			if !dispatched {
				if errors.Is(err, store.ErrCheckpointUncertain) {
					failure := cliError{hint: err.Error()}
					errors.As(err, &failure)
					failure.exit, failure.code = 1, "state_save_failed"
					failure.msg = "batch receipt was published, but its durability could not be confirmed"
					failure.hint = "Recovered item outcomes are shown. " + failure.hint
					return resp, false, failure
				}
				return resp, false, cliError{exit: 1, code: "state_save_failed", msg: "batch idempotency key was not recorded", hint: "Recovered item outcomes are shown; restore state write access before using this command key"}
			}
			return resp, false, draftBatchCheckpointError(err, "draft batch finished, but its final receipt could not be durably saved")
		}
	}
	return resp, false, nil
}

func draftBatchCheckpointError(err error, message string) error {
	var failure cliError
	if !errors.As(err, &failure) {
		return fmt.Errorf("%s: %w", message, err)
	}
	failure.msg = message
	if errors.Is(err, store.ErrCheckpointUncertain) {
		failure.msg += ". The receipt was published, but its durability could not be confirmed"
	}
	failure.hint = "Keep the reported results and skip confirmed drafts when recovering the batch. " + failure.hint
	return failure
}

func draftCreationBatchResult(results []batchItemResponse, success int) batchResultResponse {
	// Batch rows have no hint field; retain current guidance in their error text,
	// including when these outcomes were restored from older receipts.
	for i := range results {
		if results[i].ErrorCode == "imap_draft_create_uncertain" {
			results[i].Error = withDraftRecoveryHint(results[i].Error)
		}
	}
	resp := batchResultResponse{Results: results, Count: len(results), Success: success, Failed: len(results) - success, Source: "imap"}
	if resp.Failed > 0 {
		resp.exitCode = 4
		if success > 0 {
			resp.exitCode = 10
		}
	}
	return resp
}
