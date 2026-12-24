package app

import (
	"fmt"
	"sort"
	"time"

	"protonmailcli/internal/model"
)

func cmdDraft(action string, args []string, g globalOptions, st *model.State) (any, bool, error) {
	switch action {
	case "create":
		fs, opts := newLocalDraftCreateFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		if len(opts.to) == 0 {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "at least one --to is required"}
		}
		b, err := loadBody(opts.body, opts.bodyFile, opts.stdinBody)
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
	case "update":
		fs, opts := newIMAPDraftUpdateFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		d, ok := st.Drafts[uid]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "draft not found"}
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
		d.UpdatedAt = time.Now().UTC()
		if !g.dryRun {
			st.Drafts[uid] = d
		}
		return localDraftResponse{Draft: d}, true, nil
	case "get":
		fs, opts := newIMAPDraftGetFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		d, ok := st.Drafts[uid]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "draft not found"}
		}
		return localDraftResponse{Draft: d}, false, nil
	case "list":
		ids := make([]string, 0, len(st.Drafts))
		for id := range st.Drafts {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out := make([]model.Draft, 0, len(ids))
		for _, id := range ids {
			out = append(out, st.Drafts[id])
		}
		return localDraftListResponse{Drafts: out, Count: len(out)}, false, nil
	case "delete":
		fs, opts := newIMAPDraftDeleteFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--draft-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if _, ok := st.Drafts[uid]; !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "draft not found"}
		}
		if !g.dryRun {
			delete(st.Drafts, uid)
		}
		return draftDeleteResponse{Deleted: true, DraftID: uid}, true, nil
	case "create-many":
		fs, opts := newLocalDraftCreateManyFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "draft create-many", runtimeStdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		items, err := loadBatchManifest[draftCreateItem](opts.file, opts.fromStdin)
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		results := make([]batchItemResponse, 0, len(items))
		success := 0
		changed := false
		for i, it := range items {
			if len(it.To) == 0 {
				results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing to"})
				continue
			}
			if err := receiptOperationConflict(st, it.IdempotencyKey, "local.draft.create-item"); err != nil {
				results = append(results, batchItemResponse{Index: i, ErrorCode: "idempotency_conflict", Error: err.Error()})
				continue
			}
			b, err := loadDraftItemBody(it)
			if err != nil {
				results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: err.Error()})
				continue
			}
			payload := draftCreatePayload{To: it.To, Subject: it.Subject, Body: b}
			if found, cached, err := payload.lookup(st, it.IdempotencyKey, "local.draft.create-item"); err != nil {
				results = append(results, batchItemResponse{Index: i, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()})
				continue
			} else if found {
				item, err := replayBatchItem(cached, i)
				if err != nil {
					return nil, false, err
				}
				results = append(results, item)
				if item.OK {
					success++
				}
				continue
			}
			if g.dryRun {
				results = append(results, batchItemResponse{Index: i, OK: true, DryRun: true, To: it.To, Subject: it.Subject})
				success++
				continue
			}
			now := time.Now().UTC()
			id := fmt.Sprintf("d_%d", now.UnixNano())
			d := model.Draft{ID: id, To: it.To, Subject: it.Subject, Body: b, CreatedAt: now, UpdatedAt: now}
			st.Drafts[id] = d
			changed = true
			result := batchItemResponse{Index: i, OK: true, DraftID: id, CreatePath: "local_state"}
			if err := idempotencyStore(st, it.IdempotencyKey, "local.draft.create-item", payload, result); err != nil {
				return nil, false, err
			}
			results = append(results, result)
			success++
		}
		resp := batchResultResponse{Results: results, Count: len(results), Success: success, Failed: len(results) - success, Source: "local"}
		if success == 0 && len(results) > 0 {
			resp.exitCode = 1
		} else if success > 0 && (len(results)-success) > 0 {
			resp.exitCode = 10
		}
		return resp, changed, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown draft action: " + action}
	}
}
