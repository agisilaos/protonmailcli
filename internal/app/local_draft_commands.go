package app

import (
	"fmt"
	"sort"
	"time"

	"protonmailcli/internal/model"
)

func (a App) cmdDraft(action string, args []string, g globalOptions, st *model.State) (any, bool, error) {
	switch action {
	case "create":
		return a.cmdLocalDraftCreate(args, g, st)
	case "create-many":
		return a.cmdLocalDraftCreateMany(args, g, st)
	case "list":
		return listLocalDrafts(st), false, nil
	}
	target, err := parseDraftTarget(action, args)
	if err != nil {
		return nil, false, err
	}
	d, ok := st.Drafts[target.uid]
	if !ok {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "draft not found"}
	}
	switch action {
	case "delete":
		if !g.dryRun {
			delete(st.Drafts, target.uid)
		}
		return draftDeleteResponse{Deleted: true, DraftID: target.uid}, true, nil
	case "update":
		if err := target.applyUpdate(a.Stdin, &d.Subject, &d.Body); err != nil {
			return nil, false, err
		}
		d.UpdatedAt = time.Now().UTC()
		if !g.dryRun {
			st.Drafts[target.uid] = d
		}
		return localDraftResponse{Draft: d}, true, nil
	default:
		return localDraftResponse{Draft: d}, false, nil
	}
}

func listLocalDrafts(st *model.State) localDraftListResponse {
	ids := make([]string, 0, len(st.Drafts))
	for id := range st.Drafts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]model.Draft, 0, len(ids))
	for _, id := range ids {
		out = append(out, st.Drafts[id])
	}
	return localDraftListResponse{Drafts: out, Count: len(out)}
}

func (a App) cmdLocalDraftCreate(args []string, g globalOptions, st *model.State) (any, bool, error) {
	fs, opts := newLocalDraftCreateFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if len(opts.to) == 0 {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "at least one --to is required"}
	}
	b, err := loadBody(a.Stdin, opts.body, opts.bodyFile, opts.stdinBody)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if g.dryRun {
		proposed := map[string]any{"to": opts.to, "subject": opts.subject, "body": b}
		if len(opts.tags) > 0 {
			proposed["tags"] = opts.tags
		}
		return map[string]any{
			"action": "draft.create", "wouldCreate": true, "source": "local", "createPath": "local_state",
			"draft": proposed,
		}, false, nil
	}
	now := time.Now().UTC()
	id := fmt.Sprintf("d_%d", now.UnixNano())
	d := model.Draft{ID: id, To: opts.to, Subject: opts.subject, Body: b, Tags: opts.tags, CreatedAt: now, UpdatedAt: now}
	st.Drafts[id] = d
	return localDraftResponse{Draft: d, CreatePath: "local_state", Source: "local"}, true, nil
}

func (a App) cmdLocalDraftCreateMany(args []string, g globalOptions, st *model.State) (any, bool, error) {
	fs, opts := newLocalDraftCreateManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "draft create-many", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	items, err := loadBatchManifest[draftCreateItem](a.Stdin, opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	return runLocalBatch(len(items), func(i int) (batchItemResponse, bool, error) {
		return a.localDraftItem(i, items[i], g, st)
	})
}

func (a App) localDraftItem(i int, it draftCreateItem, g globalOptions, st *model.State) (batchItemResponse, bool, error) {
	if len(it.To) == 0 {
		return batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing to"}, false, nil
	}
	if err := receiptOperationConflict(st, it.IdempotencyKey, "local.draft.create-item"); err != nil {
		return batchItemResponse{Index: i, ErrorCode: "idempotency_conflict", Error: err.Error()}, false, nil
	}
	b, err := loadDraftItemBody(a.Stdin, it)
	if err != nil {
		return batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()}, false, nil
	}
	payload := draftCreatePayload{To: it.To, Subject: it.Subject, Body: b}
	if found, cached, err := payload.lookup(st, it.IdempotencyKey, "local.draft.create-item"); err != nil {
		return batchItemResponse{Index: i, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()}, false, nil
	} else if found {
		item, err := replayBatchItem(cached, i)
		return item, false, err
	}
	if g.dryRun {
		return batchItemResponse{Index: i, OK: true, DryRun: true, To: it.To, Subject: it.Subject}, false, nil
	}
	now := time.Now().UTC()
	id := fmt.Sprintf("d_%d", now.UnixNano())
	d := model.Draft{ID: id, To: it.To, Subject: it.Subject, Body: b, CreatedAt: now, UpdatedAt: now}
	st.Drafts[id] = d

	result := batchItemResponse{Index: i, OK: true, DraftID: id, CreatePath: "local_state"}
	if err := idempotencyStore(st, it.IdempotencyKey, "local.draft.create-item", payload, result); err != nil {
		return batchItemResponse{}, false, err
	}
	return result, true, nil
}
