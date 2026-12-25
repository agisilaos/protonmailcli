package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/store"
)

func (a App) credentialStore() keychain.Store {
	if a.vault != nil {
		return a.vault
	}
	return keychain.Native{}
}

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

func (a App) selectSetupStore(cfg *config.Config, path string, opts *setupFlags, interactive bool) error {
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
	} else if choice == "" && opts.passwordFile == "" && !useLocalStateMode() && interactive && a.stdinIsTTY() && a.credentialStore().Supported() {
		choice = "keychain"
	}
	if choice == "keychain" {
		if opts.passwordFile != "" {
			return authUsage("use auth migrate --to keychain to import a password file")
		}
		if useLocalStateMode() {
			return authUsage("Keychain setup requires Bridge mode")
		}
		if !a.credentialStore().Supported() {
			return credentialError(keychain.ErrUnavailable)
		}
		if !fresh {
			return authUsage("configuration already exists. Use auth login to update a Keychain password or auth migrate --to keychain for a password file")
		}
	}
	cfg.Bridge.CredentialStore = choice
	return nil
}

func (a App) confirmCredential(prompt string, defaultYes bool) (bool, error) {
	suffix := " [y/N] "
	if defaultYes {
		suffix = " [Y/n] "
	}
	if _, err := fmt.Fprint(a.Stderr, prompt+suffix); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(a.Stdin).ReadString('\n')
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

func (a App) promptBridgePassword() (string, error) {
	file, ok := a.Stdin.(*os.File)
	if !ok || !a.stdinIsTTY() {
		return "", authUsage("enter the Bridge password in an interactive terminal")
	}
	raw, err := a.readHiddenPassword(file)
	defer clear(raw)
	fmt.Fprintln(a.Stderr)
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

// The caller holds the configuration lock. Verify the destination again
// after any terminal prompts and network round trips, before Keychain I/O.
func checkBridgeConfig(path string, expected config.Bridge) error {
	info, err := os.Lstat(config.Expand(path))
	if err != nil || !info.Mode().IsRegular() {
		return configurationChanged()
	}
	current, err := config.Load(path)
	if err != nil || current.Bridge != expected {
		return configurationChanged()
	}
	return nil
}

func validCredentialLock(lock io.Closer) bool {
	held, ok := lock.(interface{ Valid() bool })
	return !ok || held.Valid()
}

func (a App) lockCredential(cfg config.Config, user string) (io.Closer, error) {
	lock, err := a.credentialStore().Lock(credentialItem(cfg, user))
	if errors.Is(err, store.ErrBusy) {
		return nil, cliError{exit: 6, code: "credential_busy", msg: "another command is updating this Bridge credential"}
	}
	if err != nil {
		return nil, cliError{exit: 3, code: "config_error", msg: "cannot lock the Bridge credential", hint: "Check access to your Application Support directory."}
	}
	return lock, nil
}

func credentialTarget(cfg config.Config, user string) string {
	return fmt.Sprintf("%q on %q (IMAP %d, SMTP %d)", user, cfg.Bridge.Host, cfg.Bridge.IMAPPort, cfg.Bridge.SMTPPort)
}
func credentialPreview(cfg config.Config, user, action string) map[string]any {
	return map[string]any{"action": action, "username": user, "host": cfg.Bridge.Host, "imapPort": cfg.Bridge.IMAPPort, "smtpPort": cfg.Bridge.SMTPPort, "credentialStore": "keychain", "dryRun": true}
}

func (a App) checkSavedPassword(item keychain.Item, password string, interactive bool) error {
	stored, err := a.credentialStore().Read(item, interactive)
	if err != nil {
		return cliError{exit: 3, code: "auth_missing", msg: "Keychain write succeeded but the saved password could not be read back", hint: "Check Keychain access before retrying."}
	}
	if stored != password {
		return credentialError(errors.New("Keychain read-back failed"))
	}
	return nil
}

func checkSetupAccount(writer *store.Writer, cfg config.Config) error {
	if !writer.Valid() {
		return authStateChanged()
	}
	st, err := writer.Load()
	if err != nil {
		return err
	}
	if effectiveBridgeUsername(cfg, &st) != cfg.Bridge.Username {
		return authUsage("the selected Bridge account differs from the setup username. Check --state or select the intended account first")
	}
	return nil
}

func (a App) setupKeychain(cfg config.Config, check func() error) (func() error, string, error) {
	user := cfg.Bridge.Username
	checks, _ := checkBridgePorts(cfg.Bridge)
	for _, check := range checks {
		status := "unreachable"
		if check.OK {
			status = "reachable"
		}
		if _, err := fmt.Fprintf(a.Stderr, "%s %q %s\n", strings.ToUpper(check.Name), check.Addr, status); err != nil {
			return nil, "", err
		}
		if check.Name == "imap" && !check.OK {
			return nil, "", cliError{exit: 4, code: "bridge_unreachable", msg: "Bridge IMAP port unreachable", hint: "Check Bridge and the IMAP port."}
		}
	}
	if _, err := fmt.Fprintf(a.Stderr, "Using macOS Keychain for %s.\n", credentialTarget(cfg, user)); err != nil {
		return nil, "", err
	}
	item := credentialItem(cfg, user)
	password, err := a.credentialStore().Read(item, true)
	original := password
	// Setup reaches this point only in an interactive terminal.
	verifySaved := func() error {
		return a.verifyCredential(item, password, true, check)
	}
	existing := err == nil
	if err == nil {
		reuse, e := a.confirmCredential("Reuse the saved Bridge password?", true)
		if e != nil {
			return nil, "", e
		}
		if reuse {
			if err := verifyBridge(cfg, user, password); err != nil {
				return nil, "", err
			}
			return verifySaved, "reused", nil
		}
	} else if !errors.Is(err, keychain.ErrMissing) {
		return nil, "", credentialError(err)
	}
	password, err = a.promptBridgePassword()
	if err != nil {
		return nil, "", err
	}
	if existing {
		if err := verifyBridge(cfg, user, password); err != nil {
			return nil, "", err
		}
		if err := a.verifyCredential(item, original, true, check); err != nil {
			return nil, "", err
		}
		if err := a.credentialStore().Replace(item, password, true); err != nil {
			return nil, "", credentialError(err)
		}
		return verifySaved, "replaced", nil
	}
	outcome, err := a.addVerifiedCredential(cfg, user, password, true, check)
	return verifySaved, outcome, err
}

func credentialOutcome(err error, outcome string, cfg config.Config, user string) error {
	if outcome == "" || err == nil {
		return err
	}
	var failure cliError
	if !errors.As(err, &failure) {
		failure = cliError{exit: 3, code: "config_error", msg: "configuration could not be saved"}
	}
	failure.msg = fmt.Sprintf("Keychain password %s for %s. Configuration was not saved. %s", outcome, credentialTarget(cfg, user), failure.msg)
	failure.hint = "Check auth status for profiles sharing this credential before retrying. " + failure.hint
	return failure
}

func (a App) verifyCredential(item keychain.Item, password string, interactive bool, check func() error) error {
	if err := check(); err != nil {
		return err
	}
	saved, err := a.credentialStore().Read(item, interactive)
	if err != nil {
		return credentialError(err)
	}
	if saved != password {
		return cliError{exit: 6, code: "credential_changed", msg: "saved Bridge password changed during verification", hint: "Review the selected account and retry."}
	}
	return check()
}

func (a App) persistCredential(cfg config.Config, user, pass string, interactive, replace bool, check func() error) error {
	if !replace {
		_, err := a.addVerifiedCredential(cfg, user, pass, interactive, check)
		return err
	}
	if err := verifyBridge(cfg, user, pass); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	item := credentialItem(cfg, user)
	if err := a.credentialStore().Save(item, pass, interactive); err != nil {
		return credentialError(err)
	}
	return a.checkSavedPassword(item, pass, interactive)
}

func (a App) addVerifiedCredential(cfg config.Config, user, pass string, interactive bool, check func() error) (string, error) {
	if err := verifyBridge(cfg, user, pass); err != nil {
		return "", err
	}
	if err := check(); err != nil {
		return "", err
	}
	return a.addCredential(credentialItem(cfg, user), pass, interactive)
}

func (a App) addCredential(item keychain.Item, pass string, interactive bool) (string, error) {
	// The same account can be used from two independent state files. Let
	// Keychain arbitrate creation rather than replacing an intervening write.
	err := a.credentialStore().Add(item, pass, interactive)
	if errors.Is(err, keychain.ErrExists) {
		existing, readErr := a.credentialStore().Read(item, interactive)
		if readErr != nil {
			return "", credentialError(readErr)
		}
		if existing != pass {
			return "", authUsage("a different password already exists for this Keychain account")
		}
		return "reused", nil
	} else if err != nil {
		return "", credentialError(err)
	} else if err := a.checkSavedPassword(item, pass, interactive); err != nil {
		return "added", err
	}
	return "added", nil
}
