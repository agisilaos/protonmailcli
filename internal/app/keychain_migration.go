package app

import (
	"errors"
	"strings"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
)

func (a App) migrateCredentials(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, to := migrateFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if *to != "keychain" || useLocalStateMode() {
		return nil, false, authUsage("use auth migrate --to keychain in Bridge mode")
	}
	if !a.credentialStore().Supported() {
		return nil, false, credentialError(keychain.ErrUnavailable)
	}
	if cfg.Bridge.CredentialStore == "keychain" {
		return nil, false, authUsage("Keychain already configured. Use auth login to update a password")
	}
	user := effectiveBridgeUsername(cfg, st)
	path, owner := st.Auth.PasswordFile, st.Auth.Username
	if path == "" {
		path, owner = cfg.Bridge.PasswordFile, cfg.Bridge.Username
	}
	if path == "" || user == "" || owner != user {
		return nil, false, authUsage("migration requires a password file belonging to the selected Bridge username")
	}
	result := credentialPreview(cfg, user, "migrate")
	result["dryRun"] = g.dryRun
	result["passwordFileRetained"] = true
	if g.dryRun {
		return result, false, nil
	}
	lock, err := lockConfiguration(g.config)
	if err != nil {
		return nil, false, err
	}
	defer g.publication.releaseAfterSave(lock)
	itemLock, err := a.lockCredential(cfg, user)
	if err != nil {
		return nil, false, err
	}
	defer g.publication.releaseAfterSave(itemLock)
	original, err := readConfigurationSnapshot(lock.Path)
	if err != nil || original.info == nil {
		return nil, false, configurationChanged()
	}
	selected := *st
	checkConfig := func() error {
		if err := original.check(lock.Path); err != nil {
			return err
		}
		if !lock.Valid() || !validCredentialLock(itemLock) {
			return configurationChanged()
		}
		if err := g.checkAuthSelection(cfg, &selected); err != nil {
			return err
		}
		return checkBridgeConfig(lock.Path, cfg.Bridge)
	}
	if err = checkConfig(); err != nil {
		return nil, false, err
	}
	raw, source, err := readPasswordSource(path)
	if err != nil {
		return nil, false, authUsage("cannot read the Bridge password file")
	}
	check := func() error {
		current, info, err := readPasswordSource(path)
		if err != nil || current != raw || !config.SameFileAccess(source, info) {
			return cliError{exit: 6, code: "config_changed", msg: "password file changed during migration", hint: "Check the selected account and password file before retrying."}
		}
		return checkConfig()
	}
	pass := strings.TrimSpace(raw)
	item := credentialItem(cfg, user)
	prior, readErr := a.credentialStore().Read(item, cfg.AllowKeychainUI)
	var outcome string
	switch {
	case errors.Is(readErr, keychain.ErrMissing):
		outcome, err = a.addVerifiedCredential(cfg, user, pass, cfg.AllowKeychainUI, check)
	case readErr != nil:
		return nil, false, credentialError(readErr)
	case prior != pass:
		return nil, false, authUsage("a different password already exists for this Keychain account")
	default:
		if err = verifyBridge(cfg, user, pass); err != nil {
			return nil, false, err
		}
		outcome = "reused"
		err = a.verifyCredential(item, pass, cfg.AllowKeychainUI, check)
	}
	failure := func(err error) error { return credentialOutcome(err, outcome, cfg, user) }
	if err != nil {
		return nil, false, failure(err)
	}
	if err = check(); err != nil {
		return nil, false, failure(err)
	}
	publishCheck := func() error {
		return a.verifyCredential(item, pass, cfg.AllowKeychainUI, check)
	}
	if err = config.EnableKeychainChecked(lock.Path, cfg.Bridge, publishCheck); err != nil {
		if errors.Is(err, config.ErrChanged) {
			return nil, false, failure(configurationChanged())
		}
		return nil, false, failure(err)
	}
	if g.publication != nil {
		expected := cfg.Bridge
		expected.PasswordFile = ""
		expected.CredentialStore = "keychain"
		g.publication.check = func() error {
			if !lock.Valid() || !validCredentialLock(itemLock) {
				return configurationChanged()
			}
			return checkBridgeConfig(lock.Path, expected)
		}
		g.publication.outcome = "Configuration migrated to Keychain for " + credentialTarget(cfg, user)
	}
	rememberKeychainUser(st, user)
	now := time.Now().UTC()
	st.Auth = model.AuthState{LoggedIn: true, Username: user, LastLoginAt: &now}
	return result, true, nil
}
