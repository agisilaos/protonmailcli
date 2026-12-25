package app

import (
	"errors"
	"os"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/output"
	"protonmailcli/internal/store"
)

func (a App) cmdSetup(args []string, g globalOptions, cfgPath string) error {
	fs, opts := newSetupFlags()
	if err := fs.Parse(args); err != nil {
		return cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if err := opts.validate(g.noInput); err != nil {
		return err
	}
	interactive := opts.interactive || (!opts.nonInteractive && !g.noInput && a.stdinIsTTY())
	original, err := readConfigurationSnapshot(cfgPath)
	if err != nil {
		return err
	}
	cfg, err := a.setupConfig(opts, interactive, cfgPath, g)
	if err != nil {
		return err
	}
	return a.finishSetup(g, cfgPath, cfg, original, interactive)
}

func (opts *setupFlags) validate(noInput bool) error {
	if opts.interactive && (noInput || opts.nonInteractive) {
		return cliError{exit: 2, code: "usage_error", msg: "--interactive conflicts with --no-input and --non-interactive"}
	}
	if err := validateSetupPort("SMTP", opts.smtpPort); err != nil {
		return err
	}
	return validateSetupPort("IMAP", opts.imapPort)
}

func (a App) setupConfig(opts *setupFlags, interactive bool, cfgPath string, g globalOptions) (config.Config, error) {
	cfg := config.Default()
	cfg.Profile = opts.profile
	cfg.Bridge.TLSCertFile = opts.certFile
	if err := a.selectSetupStore(&cfg, cfgPath, opts, interactive); err != nil {
		return cfg, err
	}
	cfg.Bridge.Host = opts.host
	cfg.Bridge.Username = opts.username
	cfg.Bridge.PasswordFile = opts.passwordFile
	cfg.Bridge.SMTPPort = opts.smtpPort
	cfg.Bridge.SMTPImplicitTLS = opts.smtpImplicitTLS
	cfg.Bridge.IMAPPort = opts.imapPort
	if interactive {
		err := a.promptSetup(&cfg)
		return cfg, err
	}
	if cfg.Bridge.Username == "" {
		g.noInput = true
		return cfg, cliError{exit: 2, code: "validation_error", msg: "--username is required in non-interactive setup", hint: g.setupHint()}
	}
	return cfg, nil
}

func (a App) finishSetup(g globalOptions, cfgPath string, cfg config.Config, original configurationSnapshot, useInteractive bool) error {
	stateIsSymlink := func() bool {
		info, err := os.Lstat(prospectiveDestination(g.statePath).physical)
		return err == nil && info.Mode()&os.ModeSymlink != 0
	}
	if stateIsSymlink() {
		return authUsage("use the real state file path for setup")
	}
	if setupPathsOverlap(cfgPath, g.statePath) {
		return authUsage("use separate paths for configuration and state")
	}
	useKeychain := cfg.Bridge.CredentialStore == "keychain"
	if useKeychain && strings.TrimSpace(cfg.Bridge.Username) == "" {
		return authUsage("Keychain setup requires a Bridge username")
	}
	if !g.dryRun {
		check := func() error { return original.check(cfgPath) }
		if useKeychain {
			if !useInteractive || !a.stdinIsTTY() {
				return authUsage("use setup --interactive in a terminal to save a Bridge password")
			}
			// Match auth commands' lock order. Hold the selection through
			// password entry, verification and configuration publication.
			writer, err := store.New(g.statePath).LockWriter()
			if errors.Is(err, store.ErrBusy) {
				return cliError{exit: 6, code: "state_busy", msg: err.Error()}
			}
			if err != nil {
				return err
			}
			defer writer.Close()
			if err := checkSetupAccount(writer, cfg); err != nil {
				return err
			}
			check = func() error {
				if err := original.check(cfgPath); err != nil {
					return err
				}
				if err := checkSetupAccount(writer, cfg); err != nil {
					return authStateChanged()
				}
				return nil
			}
		}
		if err := original.check(cfgPath); err != nil {
			return err
		}
		lock, err := lockConfiguration(cfgPath)
		if err != nil {
			return err
		}
		defer lock.Close()
		checkSelection := check
		check = func() error {
			if !lock.Valid() || stateIsSymlink() || setupPathsOverlap(lock.Path, g.statePath) {
				return configurationChanged()
			}
			return checkSelection()
		}
		if err := check(); err != nil {
			return err
		}
		var outcome string
		failure := func(err error) error { return credentialOutcome(err, outcome, cfg, cfg.Bridge.Username) }
		if useKeychain {
			itemLock, err := a.lockCredential(cfg, cfg.Bridge.Username)
			if err != nil {
				return err
			}
			defer itemLock.Close()
			checkConfig := check
			check, outcome, err = a.setupKeychain(cfg, func() error {
				if !validCredentialLock(itemLock) {
					return configurationChanged()
				}
				return checkConfig()
			})
			if err != nil {
				return failure(err)
			}
			if err := check(); err != nil {
				return failure(err)
			}
		}
		if err := lock.PublishPrivate(func() error { return config.SaveChecked(lock.Path, cfg, check) }); err != nil {
			if errors.Is(err, config.ErrChanged) {
				return failure(configurationChanged())
			}
			return failure(err)
		}
	}
	if fallbackMode(g.mode) == output.ModeHuman {
		a.printSetupSummary(g, cfgPath, cfg)
	}
	return nil
}
