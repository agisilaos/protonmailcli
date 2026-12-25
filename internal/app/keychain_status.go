package app

import (
	"errors"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
)

type credentialStatus struct {
	Username string `json:"username"`
	Bridge   string `json:"bridge"`
	Store    string `json:"credentialStore"`
	Status   string `json:"status"`
	LoggedIn bool   `json:"loggedIn"`
}

func (a App) keychainStatus(cfg config.Config, user string) credentialStatus {
	s := credentialStatus{Username: user, Bridge: cfg.Bridge.Host, Store: "keychain", Status: "missing"}
	if user == "" {
		return s
	}
	_, err := a.credentialStore().Read(credentialItem(cfg, user), false)
	switch {
	case err == nil:
		s.Status = "available"
		s.LoggedIn = true
	case errors.Is(err, keychain.ErrAccess):
		s.Status = "authorization required"
	case !errors.Is(err, keychain.ErrMissing):
		s.Status = "unavailable"
	}
	return s
}

func (a App) keychainAuthStatus(cfg config.Config, user string, dryRun bool) (any, bool, error) {
	if dryRun {
		return credentialPreview(cfg, user, "status"), false, nil
	}
	return a.keychainStatus(cfg, user), false, nil
}
