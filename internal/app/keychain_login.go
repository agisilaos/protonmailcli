package app

import (
	"fmt"
	"time"

	"protonmailcli/internal/model"
)

func keychainLoginUser(args []string, user string) (string, error) {
	fs, opts := newAuthLoginFlags()
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if opts.username != "" {
		user = opts.username
	}
	if opts.passwordFile != "" {
		return "", authUsage("Keychain login requires a hidden password prompt. Use auth migrate for a legacy file configuration")
	}
	return user, nil
}

func (a App) keychainLogin(change *keychainChange, st *model.State) (any, bool, error) {
	cfg, user := change.cfg, change.user
	now := time.Now().UTC()
	if !cfg.AllowKeychainUI {
		return nil, false, authUsage("run auth login in an interactive terminal")
	}
	if _, err := fmt.Fprintf(a.Stderr, "Update macOS Keychain for %s.\n", credentialTarget(cfg, user)); err != nil {
		return nil, false, err
	}
	pass, err := a.promptBridgePassword()
	if err != nil {
		return nil, false, err
	}
	change.lock, err = lockConfiguration(change.path)
	if err != nil {
		return nil, false, err
	}
	defer change.options.publication.releaseAfterSave(change.lock)
	if err = change.check(); err != nil {
		return nil, false, err
	}
	if err = a.persistCredential(cfg, user, pass, true, true, change.check); err != nil {
		return nil, false, err
	}
	if err := change.afterAuthorization("Keychain password saved"); err != nil {
		return nil, false, err
	}
	rememberKeychainUser(st, st.Auth.Username)
	rememberKeychainUser(st, user)
	st.Bridge.ActiveUsername = user
	st.Auth = model.AuthState{LoggedIn: true, Username: user, LastLoginAt: &now}
	return authLoginResponse{LoggedIn: true, Username: user}, true, nil
}
