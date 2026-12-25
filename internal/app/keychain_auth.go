package app

import (
	"io"
	"path/filepath"
	"slices"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func (a App) keychainAuth(route commandRoute, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	user := effectiveBridgeUsername(cfg, st)
	if useLocalStateMode() {
		return nil, false, authUsage("Keychain authentication requires Bridge mode")
	}
	switch route.action {
	case "status":
		return a.keychainAuthStatus(cfg, user, g.dryRun)
	case "login":
		if name := route.stringFlag("username"); name != "" {
			user = name
		}
		if route.stringFlag("password-file") != "" {
			return nil, false, authUsage("Keychain login requires a hidden password prompt. Use auth migrate for a legacy file configuration")
		}
	case "logout":
	default:
		return nil, false, authUsage("unknown auth action")
	}
	if strings.TrimSpace(user) == "" {
		return nil, false, authUsage("Bridge username required")
	}
	if g.dryRun {
		return credentialPreview(cfg, user, route.action), false, nil
	}
	if !a.credentialStore().Supported() {
		return nil, false, credentialError(keychain.ErrUnavailable)
	}
	itemLock, err := a.lockCredential(cfg, user)
	if err != nil {
		return nil, false, err
	}
	change := &keychainChange{
		cfg: cfg, user: user, requestedPath: g.config,
		publication: g.publication, itemLock: itemLock,
	}
	defer change.releaseLocks()
	change.resolvedPath, err = filepath.EvalSymlinks(config.Expand(g.config))
	if err != nil {
		return nil, false, configurationChanged()
	}
	if route.action == "logout" {
		yes := route.logoutYes != nil && *route.logoutYes
		return a.keychainLogout(yes, change, st)
	}
	return a.keychainLogin(change, st)
}

// Login and logout hold the item lock across the prompt and acquire the
// configuration lock only after confirmation. Both survive until state save.
type keychainChange struct {
	cfg                config.Config
	publication        *authPublication
	user, resolvedPath string
	requestedPath      string
	itemLock           io.Closer
	lock               *store.ConfigurationLock
}

func (c *keychainChange) lockAndCheck() error {
	lock, err := lockConfiguration(c.resolvedPath)
	if err != nil {
		return err
	}
	c.lock = lock
	return c.check()
}

func (c *keychainChange) releaseLocks() {
	if c.lock != nil {
		c.publication.releaseAfterSave(c.lock)
	}
	c.publication.releaseAfterSave(c.itemLock)
}

func (c *keychainChange) check() error {
	if !c.lock.Valid() || !validCredentialLock(c.itemLock) {
		return configurationChanged()
	}
	current, err := filepath.EvalSymlinks(config.Expand(c.requestedPath))
	if err != nil || current != c.resolvedPath {
		return configurationChanged()
	}
	if err := c.publication.checkSelection(); err != nil {
		return err
	}
	return checkBridgeConfig(c.resolvedPath, c.cfg.Bridge)
}

func (c *keychainChange) afterAuthorization(outcome string) error {
	detail := outcome + " for " + credentialTarget(c.cfg, c.user)
	c.publication.record(detail, c.check)
	return authStateFailure(c.check(), detail)
}

func rememberKeychainUser(st *model.State, user string) {
	if strings.TrimSpace(user) != "" && !slices.Contains(st.Bridge.KeychainUsernames, user) {
		st.Bridge.KeychainUsernames = append(st.Bridge.KeychainUsernames, user)
	}
}
