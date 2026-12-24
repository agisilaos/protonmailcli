package app

import (
	"errors"

	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

// reserveDraft persists intent before any keyed draft can be dispatched.
func reserveDraft(st *model.State, key, op string, payload any, destination string, checkpoint func(model.State) error) error {
	if key == "" {
		return nil
	}
	if err := idempotencyStore(st, key, op, payload, nil); err != nil {
		return err
	}
	rec := st.Idempotency[key]
	rec.Status = "pending"
	rec.DraftDestination = destination
	st.Idempotency[key] = rec
	if err := checkpoint(*st); err != nil {
		return cliError{exit: 1, code: "state_save_failed", msg: "cannot persist draft intent; no draft dispatched", hint: err.Error()}
	}
	return nil
}

func completeDraft(st *model.State, key, op string, payload, response any, failure *cliError, sourceID string, checkpoint func(model.State) error) error {
	if key == "" {
		return nil
	}
	destination := st.Idempotency[key].DraftDestination
	if err := idempotencyStore(st, key, op, payload, response); err != nil {
		return err
	}
	rec := st.Idempotency[key]
	rec.Status = "complete"
	rec.SourceID = sourceID
	if failure != nil {
		rec.Failure = &model.IdempotencyFailure{Exit: failure.exit, Code: failure.code, Message: failure.msg, Hint: failure.hint}
	}
	st.Idempotency[key] = rec
	if err := checkpoint(*st); err != nil {
		failure := pendingDraftError(destination)
		if errors.Is(err, store.ErrCheckpointUncertain) {
			failure.msg = "draft receipt was published, but its durability could not be confirmed"
			failure.hint = "Keep the original key and payload; a matching retry may replay the visible receipt. Retain confirmed outcomes and do not dispatch them again."
		}
		failure.hint += " Checkpoint error: " + err.Error()
		return errors.Join(failure, err)
	}
	return nil
}

// A persisted intent prevents replay after interruption or a failed receipt save.
func reserveSend(st *model.State, key, op string, payload any, sourceID string, checkpoint func(model.State) error) error {
	if key == "" {
		return nil
	}
	if err := idempotencyStore(st, key, op, payload, nil); err != nil {
		return err
	}
	rec := st.Idempotency[key]
	rec.Status = "pending"
	rec.SourceID = sourceID
	st.Idempotency[key] = rec
	if err := checkpoint(*st); err != nil {
		return cliError{exit: 1, code: "state_save_failed", msg: "cannot persist send intent; this send was not dispatched", hint: err.Error()}
	}
	return nil
}

func completeSend(st *model.State, key, op string, payload, response any, sourceID string, checkpoint func(model.State) error) error {
	if key == "" {
		return nil
	}
	if err := idempotencyStore(st, key, op, payload, response); err != nil {
		return pendingSendError("send receipt could not be encoded: " + err.Error())
	}
	rec := st.Idempotency[key]
	rec.Status = "complete"
	rec.SourceID = sourceID
	st.Idempotency[key] = rec
	if err := checkpoint(*st); err != nil {
		failure := pendingSendError("send completed but its receipt could not be saved: " + err.Error())
		if errors.Is(err, store.ErrCheckpointUncertain) {
			failure.msg = "send receipt was published, but its durability could not be confirmed"
			failure.hint = "Keep the original key and payload; a matching retry may replay the visible receipt. Do not dispatch confirmed sends again. Checkpoint error: " + err.Error()
		}
		return errors.Join(failure, err)
	}
	return nil
}
