package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func (a App) cmdDraftIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	var c *bridge.IMAPClient
	var username string
	ensureClient := func() error {
		if c != nil {
			return nil
		}
		client, user, _, err := bridgeClient(cfg, st, "")
		if err != nil {
			return err
		}
		c = client
		username = user
		return nil
	}
	defer func() {
		if c != nil {
			_ = c.Close()
		}
	}()

	switch action {
	case "list":
		fs, opts := newIMAPDraftListFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		criteria, err := buildIMAPCriteria(opts.query, "", opts.from, opts.to, "", false, "", opts.after, opts.before)
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		mailbox, err := c.DraftMailboxName()
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_draft_list_failed", msg: err.Error()}
		}
		drafts, err := c.ListMessages(mailbox, criteria)
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_draft_list_failed", msg: err.Error()}
		}
		return draftPage(drafts, mailbox, "", opts.cursor, opts.limit, true), false, nil
	case "get":
		fs, opts := newIMAPDraftGetFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		mailbox, err := resolveDraftIdentity(c, newMessageInspection(g, cfg, st, ""), opts.id)
		if err != nil {
			return nil, false, err
		}
		d, err := c.GetMessage(mailbox, uid)
		if err != nil {
			return nil, false, draftFetchError(err)
		}
		return draftResponse{
			Draft:  draftRecord{ID: imapMessageIDForMailbox(d.Mailbox, d.UID), UID: d.UID, To: d.To, Subject: d.Subject, Body: d.Body, Flags: d.Flags},
			Source: "imap",
		}, false, nil
	case "create":
		fs, opts := newIMAPDraftCreateFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		if len(opts.to) == 0 {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "at least one --to is required"}
		}
		if err := a.loadState(opts.idempotencyKey != "", "draft.create", opts.idempotencyKey); err != nil {
			return nil, false, err
		}
		if err := receiptOperationConflict(st, opts.idempotencyKey, "draft.create"); err != nil {
			return nil, false, err
		}
		if err := pendingIdempotencyError(st, opts.idempotencyKey, "draft.create"); err != nil {
			return nil, false, err
		}
		b, err := loadBody(opts.body, opts.bodyFile, opts.stdinBody)
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		payload := draftCreatePayload{To: []string(opts.to), Subject: opts.subject, Body: b}
		if found, cached, err := payload.lookup(st, opts.idempotencyKey, "draft.create"); err != nil {
			return nil, false, err
		} else if found {
			return cached, false, nil
		}
		if err := a.checkStateWrite(); err != nil {
			return nil, false, err
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		if err := bridge.ValidateMessageHeaders(username, opts.to, opts.subject, nil); err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if g.dryRun {
			if err := c.ExamineDraftDestination(); err != nil {
				return nil, false, draftCreationError(err)
			}
			return map[string]any{"action": "draft.create", "wouldCreate": true, "source": "imap"}, true, nil
		}
		raw := bridge.BuildRawMessage(username, opts.to, opts.subject, b)
		reserve := func(destination string) error {
			return reserveDraft(st, opts.idempotencyKey, "draft.create", payload, destination, a.checkpoint)
		}
		saved, createPath, err := saveDraftWithFallback(c, cfg, st, username, opts.to, opts.subject, b, raw, nil, reserve)
		var intentErr *draftIntentError
		if errors.As(err, &intentErr) {
			return nil, false, intentErr.cause
		}
		if err != nil {
			failure := draftCreationError(err)
			if saveErr := completeDraft(st, opts.idempotencyKey, "draft.create", payload, nil, &failure, "", a.checkpoint); saveErr != nil {
				return nil, false, saveErr
			}
			return nil, false, failure
		}
		resp := draftResponse{
			Draft:      draftRecord{ID: saved.ID, UID: saved.UID, To: opts.to, Subject: opts.subject, Body: b},
			CreatePath: createPath,
			Source:     "imap",
		}
		if err := completeDraft(st, opts.idempotencyKey, "draft.create", payload, resp, nil, "", a.checkpoint); err != nil {
			return resp, false, err
		}
		return resp, false, nil
	case "create-many":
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
		started := false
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
			if !started {
				if dispatchWriteErr != nil {
					return draftCreationBatchResult(results, success), false, dispatchWriteErr
				}
				if err := ensureClient(); err != nil {
					return draftCreationBatchResult(results, success), false, err
				}
				started = true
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
	case "update":
		fs, opts := newIMAPDraftUpdateFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		mailbox, err := resolveDraftIdentity(c, newMessageInspection(g, cfg, st, ""), opts.id)
		if err != nil {
			return nil, false, err
		}
		d, err := c.GetMessage(mailbox, uid)
		if err != nil {
			return nil, false, draftFetchError(err)
		}
		if flagWasSet(fs, "subject") {
			d.Subject = opts.subject
		}
		if flagWasSet(fs, "body") || opts.bodyFile != "" || opts.stdinBody {
			nextBody, err := loadDraftUpdateBody(fs, opts)
			if err != nil {
				return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
			}
			d.Body = nextBody
		}
		if err := bridge.ValidateMessageHeaders(username, d.To, d.Subject, draftThreadHeaders(d)); err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if g.dryRun {
			return map[string]any{"action": "draft.update", "draftId": imapMessageIDForMailbox(mailbox, uid), "wouldUpdate": true, "source": "imap"}, true, nil
		}
		newUID, err := c.AppendDraft(bridge.BuildRawMessageWithHeaders(username, d.To, d.Subject, d.Body, draftThreadHeaders(d)))
		if err != nil {
			if errors.Is(err, bridge.ErrAppendUncertain) {
				return nil, false, cliError{exit: 4, code: "imap_draft_update_uncertain", msg: err.Error(), hint: "Original draft " + imapMessageIDForMailbox(mailbox, uid) + " was retained. Inspect Drafts before retrying; a replacement may exist."}
			}
			return nil, false, cliError{exit: 4, code: "imap_draft_update_failed", msg: err.Error()}
		}
		if err := c.DeleteDraft(uid); err != nil {
			return nil, false, cliError{exit: 4, code: "imap_draft_update_uncertain", msg: "replacement was created but original deletion failed: " + err.Error(), hint: "Replacement " + imapMessageIDForMailbox(mailbox, newUID) + " is confirmed. Inspect original " + imapMessageIDForMailbox(mailbox, uid) + " before retrying; do not create another replacement."}
		}
		return draftResponse{
			Draft:  draftRecord{ID: imapMessageIDForMailbox(mailbox, newUID), UID: newUID, To: d.To, Subject: d.Subject, Body: d.Body},
			Source: "imap",
		}, false, nil
	case "delete":
		fs, opts := newIMAPDraftDeleteFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		mailbox, err := resolveDraftIdentity(c, newMessageInspection(g, cfg, st, ""), opts.id)
		if err != nil {
			return nil, false, err
		}
		if g.dryRun {
			return map[string]any{"action": "draft.delete", "draftId": imapMessageIDForMailbox(mailbox, uid), "wouldDelete": true, "source": "imap"}, true, nil
		}
		if err := c.DeleteDraft(uid); err != nil {
			return nil, false, cliError{exit: 4, code: "imap_draft_delete_failed", msg: err.Error()}
		}
		return struct {
			Deleted bool   `json:"deleted"`
			DraftID string `json:"draftId"`
			Source  string `json:"source"`
		}{Deleted: true, DraftID: imapMessageIDForMailbox(mailbox, uid), Source: "imap"}, false, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown draft action: " + action}
	}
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
		if strings.TrimSpace(envPassword) == "" {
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

func draftFetchError(err error) cliError {
	if errors.Is(err, bridge.ErrMessageNotFound) {
		return cliError{exit: 5, code: "not_found", msg: "draft not found"}
	}
	return cliError{exit: 4, code: "imap_draft_fetch_failed", msg: err.Error()}
}

func draftThreadHeaders(d bridge.DraftMessage) map[string]string {
	headers := map[string]string{}
	if d.InReplyTo != "" {
		headers["In-Reply-To"] = d.InReplyTo
	}
	if d.References != "" {
		headers["References"] = d.References
	}
	return headers
}

func resolveDraftIdentity(c *bridge.IMAPClient, inspection messageInspection, id string) (string, error) {
	mailbox, uid, err := parseMailboxUID(id, "Drafts")
	if err != nil {
		return "", cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	discovered, err := c.ResolveDraftMailbox()
	legacy := isLegacyDraftID(id)
	if legacy && discovered.AmbiguousLegacyID {
		reads := make([]string, 0, len(discovered.LegacyCandidates))
		for _, candidate := range discovered.LegacyCandidates {
			exactID := imapMessageIDForMailbox(candidate, uid)
			reads = append(reads, inspection.command(exactID))
		}
		return "", cliError{exit: 2, code: "validation_error", msg: fmt.Sprintf("ambiguous draft ID %q: it could refer to any of %q. Compare the messages below. Use an unambiguous exact ID for the selected Drafts mailbox, or resolve the server's Drafts configuration before retrying.\n%s", id, discovered.LegacyCandidates, strings.Join(reads, "\n"))}
	}
	if err != nil {
		return "", cliError{exit: 4, code: "imap_draft_fetch_failed", msg: err.Error()}
	}
	if !legacy && mailbox != discovered.Name {
		return "", cliError{exit: 2, code: "validation_error", msg: fmt.Sprintf("draft ID mailbox %q does not match Drafts mailbox %q", mailbox, discovered.Name)}
	}
	return discovered.Name, nil
}
