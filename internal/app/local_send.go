package app

import (
	"fmt"
	"strings"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdLocalSend(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newLocalMessageSendFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send", a.Stdout); err != nil {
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
	if err := validateSendSafety(cfg, isNonInteractiveSend(g, a.stdinIsTTY()), opts.confirm, d.ID, "", opts.force); err != nil {
		return nil, false, err
	}
	if opts.force {
		fmt.Fprintln(a.Stderr, "warning: forcing send by policy override")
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

func (a App) cmdLocalSendMany(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newLocalMessageSendManyFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message send-many", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	items, err := loadBatchManifest[sendManyItem](a.Stdin, opts.file, opts.fromStdin)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	return runLocalBatch(len(items), func(i int) (batchItemResponse, bool, error) {
		return a.localSendItem(i, items[i], g, cfg, st)
	})
}

func (a App) localSendItem(i int, it sendManyItem, g globalOptions, cfg config.Config, st *model.State) (batchItemResponse, bool, error) {
	if strings.TrimSpace(it.ConfirmSend) == "" {
		return batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "missing confirm_send", DraftID: it.DraftID}, false, nil
	}
	uid, err := parseRequiredUID(it.DraftID, "--draft-id")
	if err != nil {
		return batchItemResponse{Index: i, OK: false, ErrorCode: "validation_error", Error: "invalid draft_id"}, false, nil
	}
	d, ok := st.Drafts[uid]
	if !ok {
		return batchItemResponse{Index: i, OK: false, ErrorCode: "not_found", Error: "draft not found", DraftID: it.DraftID}, false, nil
	}
	if err := validateSendSafety(cfg, isNonInteractiveSend(g, a.stdinIsTTY()), it.ConfirmSend, it.DraftID, uid, false); err != nil {
		code := errorCodeFromErr(err, "confirmation_required")
		return batchItemResponse{Index: i, OK: false, ErrorCode: code, Error: code, DraftID: it.DraftID}, false, nil
	}
	payload := localSendPayload{DraftID: d.ID, To: d.To, Subject: d.Subject, Body: d.Body}
	if found, cached, err := payload.lookup(st, it.IdempotencyKey); err != nil {
		return batchItemResponse{Index: i, DraftID: it.DraftID, ErrorCode: errorCodeFromErr(err, "idempotency_conflict"), Error: err.Error()}, false, nil
	} else if found {
		item, err := replayBatchItem(cached, i)
		return item, false, err
	}
	if g.dryRun {
		return batchItemResponse{Index: i, OK: true, DraftID: it.DraftID, DryRun: true, SendPath: "local_state"}, false, nil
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

	result := batchItemResponse{Index: i, OK: true, DraftID: it.DraftID, SendPath: "local_state", SentAt: now.Format(time.RFC3339)}
	if err := idempotencyStore(st, it.IdempotencyKey, localSendOperation, payload, result); err != nil {
		return batchItemResponse{}, false, err
	}
	return result, true, nil
}
