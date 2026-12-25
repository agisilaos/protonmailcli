package app

import (
	"errors"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

type draftCreation struct {
	message                  bridge.SendInput
	key, operation, sourceID string
	payload                  any
}

func (a App) createIMAPDraft(c *bridge.IMAPClient, cfg config.Config, st *model.State, req draftCreation) (draftResponse, error) {
	m := req.message
	raw := bridge.BuildRawMessageWithHeaders(m.From, m.To, m.Subject, m.Body, m.ExtraHeaders)
	reserve := func(destination string) error {
		return reserveDraft(st, req.key, req.operation, req.payload, destination, a.checkpoint)
	}
	saved, path, err := a.transport.saveDraftWithFallback(c, cfg, st, m.From, m.To, m.Subject, m.Body, raw, m.ExtraHeaders, reserve)
	var intentErr *draftIntentError
	if errors.As(err, &intentErr) {
		return draftResponse{}, intentErr.cause
	}
	if err != nil {
		failure := draftCreationError(err)
		if saveErr := completeDraft(st, req.key, req.operation, req.payload, nil, &failure, req.sourceID, a.checkpoint); saveErr != nil {
			return draftResponse{}, saveErr
		}
		return draftResponse{}, failure
	}
	return draftResponse{
		Draft:      draftRecord{ID: saved.ID, UID: saved.UID, To: m.To, Subject: m.Subject, Body: m.Body},
		CreatePath: path, Source: "imap",
	}, nil
}
