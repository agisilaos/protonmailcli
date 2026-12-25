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
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "draft create-many", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	if err := a.checkBatchKey(st, opts.idempotencyKey, "draft.create-many"); err != nil {
		return nil, false, err
	}
	items, err := loadBatchManifest[draftCreateItem](a.Stdin, opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	run := draftBatchRun{imapBatch: imapBatch{app: a, cfg: cfg, state: st, options: g, key: opts.idempotencyKey}}
	if err := run.checkItems(items); err != nil {
		return nil, false, err
	}
	defer run.close()

	var payload []draftCreateBatchPayloadItem
	if opts.idempotencyKey != "" {
		run.batch, err = prepareDraftBatch(a.Stdin, items, st, opts.idempotencyKey)
		if err != nil {
			return nil, false, cliError{exit: 1, code: "batch_snapshot_failed", msg: err.Error()}
		}
		defer func() {
			if err := run.batch.close(); err != nil {
				fmt.Fprintf(a.Stderr, "warning: draft snapshot cleanup failed: %v\n", err)
			}
		}()
		payload = run.batch.payload
	}
	if found, cached, err := idempotencyLookup(st, opts.idempotencyKey, "draft.create-many", payload); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}

	run.examineDestination = sync.OnceValue(func() error { return run.client.ExamineDraftDestination() })
	run.result = newBatchResult("imap", len(items))
	for i, item := range items {
		if err := run.createItem(i, item); err != nil {
			return draftCreationBatchResult(run.result.Results, run.result.Success), false, err
		}
	}
	resp := draftCreationBatchResult(run.result.Results, run.result.Success)
	if !g.dryRun {
		if err := completeDraft(st, opts.idempotencyKey, "draft.create-many", payload, resp, nil, "", a.checkpoint); err != nil {
			return resp, false, run.completionError(err)
		}
	}
	return resp, false, nil
}

type draftBatchRun struct {
	imapBatch
	batch                     *preparedDraftBatch
	dispatchWriteErr          error
	examineDestination        func() error
	batchReserved, dispatched bool
}

func (r *draftBatchRun) checkItems(items []draftCreateItem) error {
	a, st, key := r.app, r.state, r.key
	var itemKeys []string
	if key == "" {
		keyed := false
		for _, item := range items {
			itemKeys = append(itemKeys, item.IdempotencyKey)
			keyed = keyed || item.IdempotencyKey != ""
		}
		if err := a.loadState(keyed, "imap.draft.create-item", itemKeys...); err != nil {
			return err
		}
	}
	_, replay := st.Idempotency[key]
	// A completed command receipt takes precedence over its item records.
	// Without one, report unfinished items before consuming any body source.
	if key == "" || !replay {
		for _, item := range items {
			if err := pendingIdempotencyError(st, item.IdempotencyKey, "imap.draft.create-item"); err != nil {
				return err
			}
		}
	}

	// Report preceding validation and replay results before failing a fresh row.
	if key == "" {
		r.dispatchWriteErr = a.checkBatchStateWrite(st, r.options.dryRun, "imap.draft.create-item", itemKeys...)
	} else {
		r.dispatchWriteErr = a.checkStateWrite()
	}
	return nil
}

func (r *draftBatchRun) createItem(i int, it draftCreateItem) error {
	st, batch := r.state, r.batch
	if len(it.To) == 0 {
		r.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing to"})
		return nil
	}
	if err := draftItemKeyConflict(st, it.IdempotencyKey, r.key); err != nil {
		r.result.add(batchItemResponse{Index: i, ErrorCode: "idempotency_conflict", Error: err.Error()})
		return nil
	}
	var b string
	var err error
	switch {
	case batch == nil || it.BodyFile == "":
		b, err = loadDraftItemBody(r.app.Stdin, it)
	case batch.payload[i].bodyError != nil:
		err = batch.payload[i].bodyError
	default:
		b, err = batch.readSnapshotBody(i)
		if err != nil {
			hint := "Restore temporary storage and retry with the same batch key."
			if r.batchReserved {
				hint = "The batch key remains pending. Keep the key and state, and reconcile the preceding rows in INBOX and Drafts before retrying missing drafts."
			}
			return cliError{
				exit: 1, code: "batch_snapshot_failed", msg: fmt.Sprintf("read private draft snapshot for item %d: %v", i, err), hint: hint,
			}
		}
	}
	if err != nil {
		r.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()})
		return nil
	}
	from := effectiveBridgeUsername(r.cfg, st)
	if err := bridge.ValidateMessageHeaders(from, it.To, it.Subject, nil); err != nil {
		r.result.add(batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()})
		return nil
	}
	payload := draftCreatePayload{To: it.To, Subject: it.Subject, Body: b}
	if found, cached, err := payload.lookup(st, it.IdempotencyKey, "imap.draft.create-item"); err != nil {
		r.result.add(draftBatchFailure(i, err))
		return nil
	} else if found {
		return r.replay(cached, i)
	}
	if r.dispatchWriteErr != nil {
		return r.dispatchWriteErr
	}
	if err := r.connect(""); err != nil {
		return err
	}
	if r.options.dryRun {
		if err := r.examineDestination(); err != nil {
			failure := draftCreationError(err)
			r.result.add(draftBatchFailure(i, failure))
			return nil
		}
		r.result.add(batchItemResponse{Index: i, OK: true, DryRun: true, To: it.To, Subject: it.Subject})
		return nil
	}
	return r.dispatchDraft(i, it, payload)
}

func (r *draftBatchRun) dispatchDraft(i int, it draftCreateItem, payload draftCreatePayload) error {
	st, batch := r.state, r.batch
	raw := bridge.BuildRawMessage(r.username, it.To, it.Subject, payload.Body)
	reserve := func(destination string) error {
		if batch != nil && !r.batchReserved {
			if err := reserveDraft(st, r.key, "draft.create-many", batch.payload, destination, r.app.checkpoint); err != nil {
				return err
			}
			r.batchReserved = true
		}
		if err := reserveDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, destination, r.app.checkpoint); err != nil {
			return err
		}
		r.dispatched = true
		return nil
	}
	saved, createPath, err := r.app.transport.saveDraftWithFallback(r.client, r.cfg, st, r.username, it.To, it.Subject, payload.Body, raw, nil, reserve)
	var intentErr *draftIntentError
	if errors.As(err, &intentErr) {
		message := fmt.Sprintf("could not save draft intent for batch row %d. This row was not dispatched", i)
		if r.batchReserved {
			message += ". The batch key remains pending"
		}
		return draftBatchCheckpointError(intentErr.cause, message)
	}
	if err != nil {
		failure := draftCreationError(err)
		r.result.add(draftBatchFailure(i, failure))
		if saveErr := completeDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, nil, &failure, "", r.app.checkpoint); saveErr != nil {
			message := fmt.Sprintf("could not save the %s outcome for draft batch row %d", failure.code, i)
			return draftBatchCheckpointError(saveErr, message)
		}
		return nil
	}
	result := batchItemResponse{Index: i, OK: true, DraftID: saved.ID, UID: saved.UID, CreatePath: createPath}
	r.result.add(result)

	if err := completeDraft(st, it.IdempotencyKey, "imap.draft.create-item", payload, result, nil, "", r.app.checkpoint); err != nil {
		message := fmt.Sprintf("created draft %s for batch row %d, but its receipt could not be saved", saved.ID, i)
		return draftBatchCheckpointError(err, message)
	}
	return nil
}

func (r *draftBatchRun) completionError(err error) error {
	if !r.dispatched {
		if errors.Is(err, store.ErrCheckpointUncertain) {
			failure := cliError{hint: err.Error()}
			errors.As(err, &failure)
			failure.exit, failure.code = 1, "state_save_failed"
			failure.msg = "batch receipt was published, but its durability could not be confirmed"
			failure.hint = "Recovered item outcomes are shown. " + failure.hint
			return failure
		}
		return cliError{exit: 1, code: "state_save_failed", msg: "batch idempotency key was not recorded", hint: "Recovered item outcomes are shown; restore state write access before using this command key"}
	}
	return draftBatchCheckpointError(err, "draft batch finished, but its final receipt could not be durably saved")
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

func draftBatchFailure(index int, err error) batchItemResponse {
	row := batchItemResponse{Index: index, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()}
	var ce cliError
	if errors.As(err, &ce) && ce.code == "auth_missing" && ce.hint != "" {
		row.Error += " " + ce.hint
	}
	return row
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
	failureExit := 3
	for _, row := range results {
		if row.ErrorCode != "auth_missing" {
			failureExit = 4
			break
		}
	}
	resp.finish(failureExit)
	return resp
}
