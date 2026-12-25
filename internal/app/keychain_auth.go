package app

import (
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func (a App) keychainAuth(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	user := effectiveBridgeUsername(cfg, st)
	if useLocalStateMode() {
		return nil, false, authUsage("Keychain authentication requires Bridge mode")
	}
	switch action {
	case "status":
		return a.keychainAuthStatus(cfg, user, g.dryRun)
	case "login":
		var err error
		user, err = keychainLoginUser(args, user)
		if err != nil {
			return nil, false, err
		}
	case "logout":
	default:
		return nil, false, authUsage("unknown auth action")
	}
	if strings.TrimSpace(user) == "" {
		return nil, false, authUsage("Bridge username required")
	}
	if g.dryRun {
		return credentialPreview(cfg, user, action), false, nil
	}
	if !a.credentialStore().Supported() {
		return nil, false, credentialError(keychain.ErrUnavailable)
	}
	itemLock, err := a.lockCredential(cfg, user)
	if err != nil {
		return nil, false, err
	}
	defer g.publication.releaseAfterSave(itemLock)
	path, err := filepath.EvalSymlinks(config.Expand(g.config))
	if err != nil {
		return nil, false, configurationChanged()
	}
	change := &keychainChange{
		cfg: cfg, options: g, user: user, path: path,
		selected: *st, itemLock: itemLock,
	}
	if action == "logout" {
		return a.keychainLogout(args, change, st)
	}
	return a.keychainLogin(change, st)
}

// Login and logout hold the item lock across the prompt and acquire the
// configuration lock only after confirmation. Both survive until state save.
type keychainChange struct {
	cfg        config.Config
	options    globalOptions
	user, path string
	selected   model.State
	itemLock   io.Closer
	lock       *store.ConfigurationLock
}

func (c *keychainChange) check() error {
	if !c.lock.Valid() || !validCredentialLock(c.itemLock) {
		return configurationChanged()
	}
	current, err := filepath.EvalSymlinks(config.Expand(c.options.config))
	if err != nil || current != c.path {
		return configurationChanged()
	}
	if err := c.options.checkAuthSelection(c.cfg, &c.selected); err != nil {
		return err
	}
	return checkBridgeConfig(c.path, c.cfg.Bridge)
}

func (c *keychainChange) afterAuthorization(outcome string) error {
	detail := outcome + " for " + credentialTarget(c.cfg, c.user)
	if publication := c.options.publication; publication != nil {
		publication.check = c.check
		publication.outcome = detail
	}
	return authStateFailure(c.check(), detail)
}

func rememberKeychainUser(st *model.State, user string) {
	if strings.TrimSpace(user) != "" && !slices.Contains(st.Bridge.KeychainUsernames, user) {
		st.Bridge.KeychainUsernames = append(st.Bridge.KeychainUsernames, user)
	}
}

func authStateChanged() error {
	return cliError{exit: 6, code: "state_changed", msg: "account state changed during authentication", hint: "Check the selected account and retry."}
}

func (g globalOptions) checkAuthSelection(cfg config.Config, selected *model.State) error {
	if g.authWriter == nil {
		return nil
	}
	if !g.authWriter.Valid() {
		return authStateChanged()
	}
	current, err := g.authWriter.Load()
	if err != nil || !reflect.DeepEqual(current, *selected) {
		return authStateChanged()
	}
	return nil
}

func authStateFailure(err error, outcome string) error {
	var failure cliError
	if outcome == "" || !errors.As(err, &failure) {
		return err
	}
	failure.msg = outcome + ". " + failure.msg
	if failure.code != "state_save_failed" || failure.hint == "" {
		failure.hint = "Local session state was not saved. Check the selected account and auth status before retrying."
	}
	return failure
}
