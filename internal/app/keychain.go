package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

var vault keychain.Store = keychain.Native{}

func credentialItem(cfg config.Config, user string) keychain.Item {
	b := cfg.Bridge
	return keychain.Item{Host: b.Host, Username: user, IMAP: b.IMAPPort, SMTP: b.SMTPPort}
}

func credentialError(err error) error {
	hint := "Unlock or authorize access to your macOS Keychain and retry interactively."
	if errors.Is(err, keychain.ErrMissing) {
		hint = "Run protonmailcli auth login for the selected Bridge account."
	}
	if errors.Is(err, keychain.ErrUnavailable) {
		hint = "Use a macOS build with cgo or choose file credentials."
	}
	return cliError{exit: 3, code: "auth_missing", msg: err.Error(), hint: hint}
}
func authUsage(msg string) error { return cliError{exit: 2, code: "validation_error", msg: msg} }

func selectSetupStore(cfg *config.Config, path string, opts *setupFlags, interactive bool) error {
	choice := opts.credentialStore
	if choice != "" && choice != "file" && choice != "keychain" {
		return authUsage("--credential-store must be keychain or file")
	}
	info, err := os.Lstat(config.Expand(path))
	fresh := os.IsNotExist(err)
	if !fresh {
		if err != nil || !info.Mode().IsRegular() {
			return cliError{exit: 3, code: "config_error", msg: "setup requires a regular configuration file", hint: "Check permissions and use the real file path."}
		}
		prev, err := config.Load(path)
		if err != nil {
			return cliError{exit: 3, code: "config_error", msg: "cannot determine the existing credential store", hint: "Check the configuration file and PMAIL_OUTPUT or PMAIL_TIMEOUT settings."}
		}
		if prev.Bridge.CredentialStore == "keychain" && choice == "" {
			choice = "keychain"
		}
	} else if choice == "" && opts.passwordFile == "" && !useLocalStateMode() && interactive && runtimeStdinIsTTY() && keychain.Supported {
		choice = "keychain"
	}
	if choice == "keychain" {
		if opts.passwordFile != "" {
			return authUsage("use auth migrate --to keychain to import a password file")
		}
		if useLocalStateMode() {
			return authUsage("Keychain setup requires Bridge mode")
		}
		if !keychain.Supported {
			return credentialError(keychain.ErrUnavailable)
		}
		if !fresh {
			return authUsage("configuration already exists. Use auth login to update a Keychain password or auth migrate --to keychain for a password file")
		}
	}
	cfg.Bridge.CredentialStore = choice
	return nil
}

func confirmCredential(prompt string, defaultYes bool) (bool, error) {
	suffix := " [y/N] "
	if defaultYes {
		suffix = " [Y/n] "
	}
	if _, err := fmt.Fprint(runtimeStderr, prompt+suffix); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(runtimeStdinReader).ReadString('\n')
	if errors.Is(err, io.EOF) && !defaultYes {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read confirmation: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "":
		return defaultYes, nil
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	}
	return false, authUsage("answer yes or no")
}

func promptBridgePassword() (string, error) {
	file, ok := runtimeStdinReader.(*os.File)
	if !ok || !isTTY(file) {
		return "", authUsage("enter the Bridge password in an interactive terminal")
	}
	if _, err := fmt.Fprint(runtimeStderr, "Bridge password (hidden): "); err != nil {
		return "", err
	}
	raw, err := term.ReadPassword(int(file.Fd()))
	defer clear(raw)
	fmt.Fprintln(runtimeStderr)
	if err != nil {
		return "", fmt.Errorf("read Bridge password: %w", err)
	}
	if len(raw) == 0 || len(raw) > 65536 {
		return "", authUsage("enter a nonempty Bridge password up to 64 KiB")
	}
	return string(raw), nil
}

func verifyBridge(cfg config.Config, user, password string) error {
	c, err := dialBridge(cfg, user, password, nil)
	if err != nil {
		return err
	}
	return c.Close()
}

func saveCredential(cfg config.Config, user, password string, interactive bool) error {
	if err := verifyBridge(cfg, user, password); err != nil {
		return err
	}
	item := credentialItem(cfg, user)
	if err := vault.Save(item, password, interactive); err != nil {
		return credentialError(err)
	}
	return checkSavedPassword(item, password, interactive)
}

func checkSavedPassword(item keychain.Item, password string, interactive bool) error {
	stored, err := vault.Read(item, interactive)
	if err != nil {
		return cliError{exit: 3, code: "auth_missing", msg: "Keychain write succeeded but the saved password could not be read back", hint: "Check Keychain access before retrying."}
	}
	if stored != password {
		return credentialError(errors.New("Keychain read-back failed"))
	}
	return nil
}

func setupKeychain(cfg config.Config, g globalOptions, interactive bool) error {
	user := cfg.Bridge.Username
	if strings.TrimSpace(user) == "" {
		return authUsage("Keychain setup requires a Bridge username")
	}
	if g.dryRun {
		return nil
	}
	if !interactive || !runtimeStdinIsTTY() {
		return authUsage("use setup --interactive in a terminal to save a Bridge password")
	}
	st, err := store.New(g.statePath).Load()
	if err != nil {
		return err
	}
	if effectiveBridgeUsername(cfg, &st) != user {
		return authUsage("the selected Bridge account differs from the setup username. Check --state or select the intended account first")
	}
	checks, _ := checkBridgePorts(cfg.Bridge)
	for _, check := range checks {
		status := "unreachable"
		if check.OK {
			status = "reachable"
		}
		if _, err := fmt.Fprintf(runtimeStderr, "%s %q %s\n", strings.ToUpper(check.Name), check.Addr, status); err != nil {
			return err
		}
		if check.Name == "imap" && !check.OK {
			return cliError{exit: 4, code: "bridge_unreachable", msg: "Bridge IMAP port unreachable", hint: "Check Bridge and the IMAP port."}
		}
	}
	if _, err := fmt.Fprintf(runtimeStderr, "Using macOS Keychain for %q.\n", user); err != nil {
		return err
	}
	item := credentialItem(cfg, user)
	password, err := vault.Read(item, true)
	existing := err == nil
	if err == nil {
		reuse, e := confirmCredential("Reuse the saved Bridge password?", true)
		if e != nil {
			return e
		}
		if reuse {
			return verifyBridge(cfg, user, password)
		}
	} else if !errors.Is(err, keychain.ErrMissing) {
		return credentialError(err)
	}
	password, err = promptBridgePassword()
	if err != nil {
		return err
	}
	if existing {
		return saveCredential(cfg, user, password, true)
	}
	return addCredential(cfg, user, password, true)
}

type credentialStatus struct {
	Username string `json:"username"`
	Bridge   string `json:"bridge"`
	Store    string `json:"credentialStore"`
	Status   string `json:"status"`
	LoggedIn bool   `json:"loggedIn"`
}

func keychainStatus(cfg config.Config, user string) credentialStatus {
	s := credentialStatus{Username: user, Bridge: cfg.Bridge.Host, Store: "keychain", Status: "missing"}
	if user == "" {
		return s
	}
	_, err := vault.Read(credentialItem(cfg, user), false)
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

func keychainAuth(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	user := effectiveBridgeUsername(cfg, st)
	if useLocalStateMode() {
		return nil, false, authUsage("Keychain authentication requires Bridge mode")
	}
	if action == "status" {
		return keychainStatus(cfg, user), false, nil
	}
	if action == "login" {
		fs, opts := newAuthLoginFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, err
		}
		if opts.username != "" {
			user = opts.username
		}
		if opts.passwordFile != "" {
			return nil, false, authUsage("Keychain login requires a hidden password prompt. Use auth migrate for a legacy file configuration")
		}
	}
	if action != "login" && action != "logout" {
		return nil, false, authUsage("unknown auth action")
	}
	if strings.TrimSpace(user) == "" {
		return nil, false, authUsage("Bridge username required")
	}
	if g.dryRun {
		return map[string]any{"action": action, "username": user, "credentialStore": "keychain", "dryRun": true}, false, nil
	}
	now := time.Now().UTC()
	if action == "logout" {
		fs, yes := logoutFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, err
		}
		if !*yes {
			confirmed := false
			if cfg.AllowKeychainUI {
				var err error
				confirmed, err = confirmCredential(fmt.Sprintf("Remove the saved Keychain password for %q on %q?", user, cfg.Bridge.Host), false)
				if err != nil {
					return nil, false, err
				}
			}
			if !confirmed {
				return nil, false, cliError{exit: 7, code: "confirmation_required", msg: fmt.Sprintf("Keychain logout for %q was not confirmed", user), hint: "Review --dry-run auth logout before using auth logout --yes."}
			}
		}
		err := vault.Delete(credentialItem(cfg, user), cfg.AllowKeychainUI)
		if err != nil && !errors.Is(err, keychain.ErrMissing) {
			return nil, false, credentialError(err)
		}
		st.Auth.LoggedIn = false
		st.Auth.LastLogoutAt = &now
		return authLoginResponse{Username: user}, true, nil
	}
	if !cfg.AllowKeychainUI {
		return nil, false, authUsage("run auth login in an interactive terminal")
	}
	if _, err := fmt.Fprintf(runtimeStderr, "Update macOS Keychain for %q on %q.\n", user, cfg.Bridge.Host); err != nil {
		return nil, false, err
	}
	pass, err := promptBridgePassword()
	if err != nil {
		return nil, false, err
	}
	if err = saveCredential(cfg, user, pass, true); err != nil {
		return nil, false, err
	}
	st.Bridge.ActiveUsername = user
	st.Auth = model.AuthState{LoggedIn: true, Username: user, LastLoginAt: &now}
	return authLoginResponse{LoggedIn: true, Username: user}, true, nil
}

func migrateCredentials(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, to := migrateFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if *to != "keychain" || useLocalStateMode() {
		return nil, false, authUsage("use auth migrate --to keychain in Bridge mode")
	}
	if !vault.Supported() {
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
	result := map[string]any{"username": user, "credentialStore": "keychain", "dryRun": g.dryRun, "passwordFileRetained": true}
	if g.dryRun {
		return result, false, nil
	}
	lock, err := lockConfiguration(g.config)
	if err != nil {
		return nil, false, err
	}
	defer lock.Close()
	current, err := config.Load(g.config)
	if err != nil || current.Bridge != cfg.Bridge {
		return nil, false, configurationChanged()
	}
	pass, err := readPasswordFile(path)
	if err != nil {
		return nil, false, authUsage("cannot read the Bridge password file")
	}
	if err := addCredential(cfg, user, pass, cfg.AllowKeychainUI); err != nil {
		return nil, false, err
	}
	if err = config.EnableKeychain(g.config, cfg.Bridge); err != nil {
		return nil, false, cliError{exit: 3, code: "config_error", msg: "Keychain item saved but configuration switch failed", hint: "Check file permissions and the configuration path before retrying migration."}
	}
	now := time.Now().UTC()
	st.Auth = model.AuthState{LoggedIn: true, Username: user, LastLoginAt: &now}
	return result, true, nil
}

func addCredential(cfg config.Config, user, pass string, interactive bool) error {
	if err := verifyBridge(cfg, user, pass); err != nil {
		return err
	}
	// The same account can be used from two independent state files. Let
	// Keychain arbitrate creation rather than replacing an intervening write.
	item := credentialItem(cfg, user)
	err := vault.Add(item, pass, interactive)
	if errors.Is(err, keychain.ErrExists) {
		existing, readErr := vault.Read(item, interactive)
		if readErr != nil {
			return credentialError(readErr)
		}
		if existing != pass {
			return authUsage("a different password already exists for this Keychain account")
		}
	} else if err != nil {
		return credentialError(err)
	} else if err := checkSavedPassword(item, pass, interactive); err != nil {
		return err
	}
	return nil
}
