package app

import (
	"fmt"
	"strings"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func cmdLocalSend(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newLocalMessageSendFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	uid, err := parseRequiredUID(opts.draftID, "--draft-id")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	d, ok := st.Drafts[uid]
	if !ok {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "draft not found"}
	}
	if err := validateSendSafety(cfg, isNonInteractiveSend(g, runtimeStdinIsTTY()), opts.confirm, d.ID, "", opts.force); err != nil {
		return nil, false, err
	}
	if opts.force {
		fmt.Fprintln(runtimeStderr, "warning: forcing send by policy override")
	}
	if g.dryRun {
		return sendPlanResponse{Action: "send", DraftID: d.ID, WouldSend: true, DryRun: true, SendPath: "local_state", Source: "local"}, false, nil
	}
	from := firstNonEmpty(st.Auth.Username, cfg.Bridge.Username, "local@example.invalid")
	now := time.Now().UTC()
	d.SentAt = &now
	msgID := fmt.Sprintf("m_%d", now.UnixNano())
	m := model.Message{ID: msgID, DraftID: d.ID, From: from, To: d.To, Subject: d.Subject, Body: d.Body, Tags: d.Tags, SentAt: now}
	st.Messages[msgID] = m
	st.Drafts[d.ID] = d
	return messageSendResponse{Sent: true, Message: m, SendPath: "local_state", Source: "local"}, true, nil
}

func cmdLocalSendMany(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newLocalMessageSendManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send-many", runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	items, err := loadBatchManifest[sendManyItem](opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	results := make([]batchItemResponse, 0, len(items))
	success := 0
	changed := false
	for i, it := range items {
		if strings.TrimSpace(it.ConfirmSend) == "" {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing confirm_send", DraftID: it.DraftID})
			continue
		}
		uid, err := parseRequiredUID(it.DraftID, "--draft-id")
		if err != nil {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "invalid draft_id"})
			continue
		}
		d, ok := st.Drafts[uid]
		if !ok {
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: "not_found", Error: "draft not found", DraftID: it.DraftID})
			continue
		}
		if err := validateSendSafety(cfg, isNonInteractiveSend(g, runtimeStdinIsTTY()), it.ConfirmSend, it.DraftID, uid, false); err != nil {
			code := errorCodeFromErr(err, "confirmation_required")
			results = append(results, batchItemResponse{Index: i, OK: false, ErrorCode: code, Error: code, DraftID: it.DraftID})
			continue
		}
		payload := localSendPayload{DraftID: d.ID, To: d.To, Subject: d.Subject, Body: d.Body}
		if found, cached, err := payload.lookup(st, it.IdempotencyKey); err != nil {
			results = append(results, batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()})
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
			results = append(results, batchItemResponse{Index: i, OK: true, DraftID: it.DraftID, DryRun: true, SendPath: "local_state"})
			success++
			continue
		}
		now := time.Now().UTC()
		d.SentAt = &now
		msgID := fmt.Sprintf("m_%d", now.UnixNano())
		from := firstNonEmpty(st.Auth.Username, cfg.Bridge.Username)
		if from == "" {
			from = "local@example.com"
		}
		m := model.Message{ID: msgID, DraftID: d.ID, From: from, To: d.To, Subject: d.Subject, Body: d.Body, Tags: d.Tags, SentAt: now}
		st.Messages[msgID] = m
		st.Drafts[d.ID] = d
		changed = true
		result := batchItemResponse{Index: i, OK: true, DraftID: it.DraftID, SendPath: "local_state", SentAt: now.Format(time.RFC3339)}
		if err := idempotencyStore(st, it.IdempotencyKey, localSendOperation, payload, result); err != nil {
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
}
