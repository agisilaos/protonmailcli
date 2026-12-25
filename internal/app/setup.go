package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/output"
	"protonmailcli/internal/store"
)

// bufio.Reader can return a whole line before reporting an error from the same read.
type setupInputReader struct {
	reader  io.Reader
	failure error
}

func (r *setupInputReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.failure = err
	}
	return n, err
}

func validateSetupPort(protocol string, port int) error {
	if port < 1 || port > 65535 {
		return cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be from 1 to 65535"}
	}
	return nil
}

func (a App) cmdSetup(args []string, g globalOptions, cfgPath string) error {
	fs, opts := newSetupFlags()
	if err := fs.Parse(args); err != nil {
		return cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if opts.interactive && (g.noInput || opts.nonInteractive) {
		return cliError{exit: 2, code: "usage_error", msg: "--interactive conflicts with --no-input and --non-interactive"}
	}
	if err := validateSetupPort("SMTP", opts.smtpPort); err != nil {
		return err
	}
	if err := validateSetupPort("IMAP", opts.imapPort); err != nil {
		return err
	}
	useInteractive := opts.interactive || (!opts.nonInteractive && !g.noInput && a.stdinIsTTY())
	cfg := config.Default()
	cfg.Profile = opts.profile
	cfg.Bridge.TLSCertFile = opts.certFile
	original, err := readConfigurationSnapshot(cfgPath)
	if err != nil {
		return err
	}
	if err := a.selectSetupStore(&cfg, cfgPath, opts, useInteractive); err != nil {
		return err
	}
	cfg.Bridge.Host = opts.host
	cfg.Bridge.Username = opts.username
	cfg.Bridge.PasswordFile = opts.passwordFile
	cfg.Bridge.SMTPPort = opts.smtpPort
	cfg.Bridge.SMTPImplicitTLS = opts.smtpImplicitTLS
	cfg.Bridge.IMAPPort = opts.imapPort
	if useInteractive {
		input := &setupInputReader{reader: a.Stdin}
		r := bufio.NewReader(input)
		prompts := &commandOutput{writer: a.Stderr}
		var askErr error
		readAnswer := func(prompt string, final bool) string {
			if askErr != nil {
				return ""
			}
			if _, err := fmt.Fprint(prompts, prompt); err != nil {
				askErr = fmt.Errorf("write setup prompt: %w", err)
				return ""
			}
			answer, err := r.ReadString('\n')
			if input.failure != nil {
				err = input.failure
			}
			answer = strings.TrimSuffix(strings.TrimSuffix(answer, "\n"), "\r")
			if err != nil && !(final && errors.Is(err, io.EOF) && strings.TrimSpace(answer) != "") {
				askErr = fmt.Errorf("read setup input: %w", err)
				return ""
			}
			return answer
		}
		ask := func(prompt string, final bool) string { return strings.TrimSpace(readAnswer(prompt, final)) }
		if v := ask(fmt.Sprintf("Open Proton Mail Bridge and find your account’s mailbox details.\nPress Enter to accept a default in brackets.\nProfile [%s]: ", cfg.Profile), false); v != "" {
			cfg.Profile = v
		}
		if v := ask(fmt.Sprintf("Bridge host [%s]: ", cfg.Bridge.Host), false); v != "" {
			cfg.Bridge.Host = v
		}
		askPort := func(protocol string, port *int) {
			prompt := fmt.Sprintf("Bridge %s port [%d]", protocol, *port)
			if protocol == "SMTP" {
				mode := "starttls"
				if cfg.Bridge.SMTPImplicitTLS {
					mode = "implicit"
				}
				prompt += fmt.Sprintf(" (optional mode after port: starttls or implicit, default %s)", mode)
			}
			answer := ask(prompt+": ", false)
			if fields := strings.Fields(answer); protocol == "SMTP" && len(fields) == 2 {
				switch mode := strings.ToLower(fields[1]); mode {
				case "implicit", "starttls":
					cfg.Bridge.SMTPImplicitTLS = mode == "implicit"
					answer = fields[0]
				default:
					askErr = cliError{exit: 2, code: "validation_error", msg: "SMTP mode must be starttls or implicit"}
					return
				}
			}
			if answer == "" {
				return
			}
			value, err := strconv.Atoi(answer)
			if err != nil {
				askErr = cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be a decimal integer from 1 to 65535"}
				return
			}
			askErr = validateSetupPort(protocol, value)
			*port = value
		}
		askPort("SMTP", &cfg.Bridge.SMTPPort)
		askPort("IMAP", &cfg.Bridge.IMAPPort)
		userPrompt := "Bridge username/email: "
		if cfg.Bridge.Username != "" {
			userPrompt = fmt.Sprintf("Bridge username/email [%s]: ", cfg.Bridge.Username)
		}
		if v := readAnswer(userPrompt, false); v != "" {
			cfg.Bridge.Username = v
		}
		if cfg.Bridge.CredentialStore != "keychain" {
			filePrompt := "Bridge password file path (optional, never type the password here): "
			if cfg.Bridge.PasswordFile != "" {
				filePrompt = "Bridge password file path (Enter keeps --smtp-password-file): "
			}
			if v := ask(filePrompt, true); v != "" {
				cfg.Bridge.PasswordFile = v
			}
		}
		if askErr != nil {
			return askErr
		}
	} else if cfg.Bridge.Username == "" {
		g.noInput = true
		return cliError{exit: 2, code: "validation_error", msg: "--username is required in non-interactive setup", hint: g.setupHint()}
	}
	stateIsSymlink := func() bool {
		info, err := os.Lstat(g.statePath)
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
		if useKeychain {
			itemLock, err := lockCredential(cfg, cfg.Bridge.Username)
			if err != nil {
				return err
			}
			defer itemLock.Close()
			checkConfig := check
			check, err = a.setupKeychain(cfg, func() error {
				if !validCredentialLock(itemLock) {
					return configurationChanged()
				}
				return checkConfig()
			})
			if err != nil {
				return err
			}
			if err := check(); err != nil {
				return err
			}
		}
		if err := lock.PublishPrivate(func() error { return config.SaveChecked(lock.Path, cfg, check) }); err != nil {
			if errors.Is(err, config.ErrChanged) {
				return configurationChanged()
			}
			var ce cliError
			if errors.As(err, &ce) {
				return ce
			}
			if cfg.Bridge.CredentialStore == "keychain" {
				return cliError{exit: 3, code: "config_error", msg: "Bridge login verified but configuration could not be saved", hint: "Check the configuration path and permissions. Rerun setup to reuse the saved Keychain item."}
			}
			return err
		}
	}
	if fallbackMode(g.mode) == output.ModeHuman {
		a.printSetupSummary(g, cfgPath, cfg)
	}
	return nil
}
