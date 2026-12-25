package app

import (
	"errors"
	"fmt"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
)

func (a App) confirmKeychainLogout(args []string, cfg config.Config, user string) error {
	fs, yes := logoutFlags()
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *yes {
		_, err := fmt.Fprintf(a.Stderr, "Removing the saved Keychain password for %s.\n", credentialTarget(cfg, user))
		return err
	}
	if cfg.AllowKeychainUI {
		confirmed, err := a.confirmCredential(fmt.Sprintf("Remove the saved Keychain password for %s?", credentialTarget(cfg, user)), false)
		if err != nil {
			return err
		}
		if confirmed {
			return nil
		}
	}
	return cliError{exit: 7, code: "confirmation_required", msg: fmt.Sprintf("Keychain logout for %q was not confirmed", user), hint: "Review --dry-run auth logout before using auth logout --yes."}
}

func (a App) keychainLogout(args []string, change *keychainChange, st *model.State) (any, bool, error) {
	cfg, user := change.cfg, change.user
	now := time.Now().UTC()
	if err := a.confirmKeychainLogout(args, cfg, user); err != nil {
		return nil, false, err
	}
	var err error
	change.lock, err = lockConfiguration(change.path)
	if err != nil {
		return nil, false, err
	}
	defer change.options.publication.releaseAfterSave(change.lock)
	if err := change.check(); err != nil {
		return nil, false, err
	}
	err = a.credentialStore().Delete(credentialItem(cfg, user), cfg.AllowKeychainUI)
	if err != nil && !errors.Is(err, keychain.ErrMissing) {
		return nil, false, credentialError(err)
	}
	outcome := "Keychain password removed"
	if errors.Is(err, keychain.ErrMissing) {
		outcome = "Keychain password was already absent"
	}
	if err := change.afterAuthorization(outcome); err != nil {
		return nil, false, err
	}
	rememberKeychainUser(st, user)
	if st.Auth.Username == user {
		st.Auth.LoggedIn = false
		st.Auth.LastLogoutAt = &now
	}
	return authLoginResponse{Username: user}, true, nil
}
